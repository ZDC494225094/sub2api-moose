package service

import (
	"context"
	"errors"
	"slices"

	"github.com/Wei-Shaw/sub2api/internal/customize/modules/multigroupbilling"
)

type APIKeyGroupSelection struct {
	Group        *Group
	Subscription *UserSubscription
}

// SelectUsableGroupForAPIKey adapts host entities to the independent policy.
// It preserves historical keys while new-key admission is still being isolated;
// no runtime toggle is advertised for this pending module yet.
func (s *APIKeyService) SelectUsableGroupForAPIKey(ctx context.Context, apiKey *APIKey, subscriptionSvc *SubscriptionService) (*APIKeyGroupSelection, error) {
	if apiKey == nil {
		return nil, ErrAPIKeyNotFound
	}
	if charge := CanvasChargeFromContext(ctx); charge != nil {
		if charge.UserID != apiKey.UserID || charge.APIKeyID != apiKey.ID {
			return nil, ErrCanvasChargeUnavailable
		}
		group, err := s.resolveAPIKeyCandidateGroup(ctx, apiKey, charge.GroupID)
		if err != nil {
			return nil, err
		}
		selection := &APIKeyGroupSelection{Group: group}
		if charge.SubscriptionID != nil {
			if subscriptionSvc == nil {
				return nil, ErrCanvasChargeUnavailable
			}
			selection.Subscription, err = subscriptionSvc.GetByID(ctx, *charge.SubscriptionID)
			if err != nil {
				return nil, err
			}
			if selection.Subscription == nil || selection.Subscription.UserID != charge.UserID || selection.Subscription.GroupID != charge.GroupID {
				return nil, ErrCanvasChargeUnavailable
			}
		}
		apiKey.Group, apiKey.GroupID = group, &charge.GroupID
		return selection, nil
	}
	policy, err := multigroupbilling.RoutingPolicy(apiKey.RoutingPolicy)
	if err != nil {
		return nil, err
	}
	if policy == multigroupbilling.NativeRouting {
		if p := ChatProbeFromContext(ctx); p != nil && p.GroupID > 0 && (apiKey.GroupID == nil || *apiKey.GroupID != p.GroupID) {
			return nil, ErrNoUsableAPIKeyGroup
		}
		// A nil selection means leave the host-loaded single Group/GroupID intact.
		// Both middleware paths continue native group/auth/subscription preflight.
		return nil, nil
	}
	key := multigroupbilling.Key{
		UserID: apiKey.UserID, Primary: apiKey.GroupID, GroupIDs: apiKey.GroupIDs,
		Platform: NormalizeAPIKeyPlatform(apiKey.Platform), Priority: apiKey.BillingPriority,
	}
	// A probe narrows the candidates to one binding. All normal platform,
	// subscription, status and balance checks still run on that binding.
	if p := ChatProbeFromContext(ctx); p != nil && p.GroupID > 0 {
		if !slices.Contains(NormalizeAPIKeyGroupIDs(apiKey.GroupID, apiKey.GroupIDs), p.GroupID) {
			return nil, ErrNoUsableAPIKeyGroup
		}
		key.Primary, key.GroupIDs = &p.GroupID, nil
	}
	if apiKey.User != nil {
		balance := apiKey.User.Balance
		key.CachedBalance = &balance
	}
	host := multigroupbilling.Host[*Group, UserSubscription]{
		ResolveGroup: func(ctx context.Context, id int64) (*multigroupbilling.Group[*Group], error) {
			group, err := s.resolveAPIKeyCandidateGroup(ctx, apiKey, id)
			if err != nil || group == nil {
				return nil, err
			}
			return &multigroupbilling.Group[*Group]{Value: group, Platform: DefaultAPIKeyPlatform(group.Platform), Active: group.IsActive(), Subscription: group.IsSubscriptionType()}, nil
		},
	}
	if subscriptionSvc != nil {
		host.ListSubscriptions = subscriptionSvc.ListUsableSubscriptionsForGroup
	}
	if s.billingBalanceResolver != nil {
		host.Balance = s.billingBalanceResolver.GetUserBalance
	}
	selected, err := multigroupbilling.Select(ctx, &key, host)
	if key.InferredPlatform != "" {
		apiKey.Platform = key.InferredPlatform
	}
	if key.ResolvedBalance != nil && apiKey.User != nil {
		apiKey.User.Balance = *key.ResolvedBalance
	}
	if errors.Is(err, multigroupbilling.ErrNoUsableGroup) {
		return nil, ErrNoUsableAPIKeyGroup
	}
	if err != nil {
		return nil, err
	}
	if selected.Group == nil {
		return &APIKeyGroupSelection{}, nil
	}
	group := selected.Group.Value
	apiKey.GroupID = &group.ID
	apiKey.Group = group
	return &APIKeyGroupSelection{Group: group, Subscription: selected.Subscription}, nil
}

func (s *APIKeyService) resolveAPIKeyCandidateGroup(ctx context.Context, apiKey *APIKey, groupID int64) (*Group, error) {
	if apiKey != nil && apiKey.Group != nil && apiKey.Group.ID == groupID {
		return apiKey.Group, nil
	}
	return s.groupRepo.GetByIDLite(ctx, groupID)
}
