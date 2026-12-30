export default {
  auth: {
    publicSettingsRetry: 'Site settings could not be loaded. Click to reload.',
    backToHome: 'Back to home',
    switchLanguage: 'Switch to Chinese',
    languageSwitchFailed: 'Could not switch languages. Please try again.',
    loginTagline: 'Create with the best ',
    loginTaglineEmphasis: 'AI models.',
    showPassword: 'Show password',
    hidePassword: 'Hide password',
    showConfirmPassword: 'Show confirmation password',
    hideConfirmPassword: 'Hide confirmation password',
    createPasswordPlaceholder: 'Choose a password',
    confirmPasswordPlaceholder: 'Re-enter password',
    otherSignInMethods: 'Other ways to sign in',
    otherSignUpMethods: 'Other ways to sign up',
    totp: {
      loginTitle: 'Two-Factor Authentication',
      loginHint: 'Enter the 6-digit code from your authenticator app',
      loginFailed: 'Verification failed, please try again',
    },
  },
  legal: {
    loginAgreementPrompt: {
      checkboxPrefix: 'I’ve read and agree to the ',
      lastDocumentSeparator: ' and ',
    },
    documentTitles: {
      terms: 'Terms of Service',
      'usage-policy': 'Usage Policy',
      'supported-regions': 'Supported Countries and Regions',
      'service-specific-terms': 'Service-Specific Terms',
    },
  },
  nav: {
    playground: 'Playground',
    operationsAnalysis: 'Operations Analysis',
    couponTemplates: 'Coupon Templates',
    rechargeCampaigns: 'Recharge Campaigns',
    marketingLottery: 'Marketing Lottery',
    lottery: 'Lottery',
  },
} as const
