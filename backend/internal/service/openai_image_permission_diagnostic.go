package service

import (
	"net/http"
	"strings"

	"github.com/tidwall/gjson"
)

type OpsImageCheck struct {
	Before         *OpsImageSignals `json:"before,omitempty"`
	Outbound       *OpsImageSignals `json:"outbound,omitempty"`
	BridgeInjected bool             `json:"bridge_injected,omitempty"`
}

type OpsImageSignals struct {
	Bytes           int  `json:"bytes"`
	Tools           int  `json:"tools"`
	ImageModel      bool `json:"image_model,omitempty"`
	Hosted          bool `json:"hosted,omitempty"`
	Namespace       bool `json:"namespace,omitempty"`
	ImageFunction   bool `json:"image_function,omitempty"`
	AdditionalTools bool `json:"additional_tools,omitempty"`
	ToolChoice      bool `json:"tool_choice,omitempty"`
}

func isOpenAIImagePermissionMessage(message string) bool {
	return strings.EqualFold(strings.TrimSpace(message), imageGenerationPermissionMessage)
}

func isOpenAIImagePermissionDenied(status int, message string) bool {
	return status == http.StatusForbidden && isOpenAIImagePermissionMessage(message)
}

func openAIImagePermissionCheck(message string, before, outbound []byte, bridgeInjected bool) *OpsImageCheck {
	if !isOpenAIImagePermissionMessage(message) {
		return nil
	}
	return &OpsImageCheck{Before: opsImageSignals(before), Outbound: opsImageSignals(outbound), BridgeInjected: bridgeInjected}
}

func opsImageSignals(body []byte) *OpsImageSignals {
	if len(body) == 0 {
		return nil
	}
	root := parseRawJSONView(body)
	signals := &OpsImageSignals{
		Bytes:           len(body),
		ImageModel:      isOpenAIImageGenerationModel(root.Get("model").String()),
		AdditionalTools: openAIJSONInputContainsImageGenTool(root.Get("input")),
		ToolChoice:      openAIJSONToolChoiceSelectsExplicitImageGeneration(root.Get("tool_choice")),
	}
	if tools := root.Get("tools"); tools.IsArray() {
		tools.ForEach(func(_, tool gjson.Result) bool {
			signals.Tools++
			signals.Hosted = signals.Hosted || isOpenAIImageGenerationType(openAIJSONString(tool.Get("type")))
			signals.Namespace = signals.Namespace || isImageGenNamespaceTool(tool)
			if openAIJSONString(tool.Get("type")) == "function" {
				function := tool.Get("function")
				if !function.IsObject() {
					function = tool
				}
				name := openAIJSONString(function.Get("name"))
				signals.ImageFunction = signals.ImageFunction || isOpenAIImageGenFunctionReference(openAIJSONString(function.Get("namespace")), name) || isOpenAIImageGenerationType(name)
			}
			return true
		})
	}
	return signals
}
