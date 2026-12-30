// Shared by public and full dictionaries; console overrides stay out of landing pages.
export default {
  auth: {
    publicSettingsRetry: '网站配置加载失败，点击重新加载',
    backToHome: '返回首页',
    switchLanguage: '切换到英文',
    languageSwitchFailed: '切换语言失败，请重试',
    loginTagline: '让顶尖 AI，成为你的',
    loginTaglineEmphasis: '创造力。',
    showPassword: '显示密码',
    hidePassword: '隐藏密码',
    showConfirmPassword: '显示确认密码',
    hideConfirmPassword: '隐藏确认密码',
    otherSignInMethods: '其他登录方式',
    otherSignUpMethods: '其他注册方式',
    signUp: '立即注册',
    totp: {
      loginTitle: '双因素认证',
      loginHint: '请输入您认证器应用显示的 6 位验证码',
      loginFailed: '验证失败，请重试',
    },
  },
  legal: {
    loginAgreementPrompt: {
      lastDocumentSeparator: '、',
    },
    documentTitles: {
      terms: '服务条款',
      'usage-policy': '使用政策',
      'supported-regions': '支持的国家和地区',
      'service-specific-terms': '服务特定条款',
    },
  },
  nav: {
    playground: '体验中心',
    operationsAnalysis: '运营分析',
    couponTemplates: '优惠券模板',
    rechargeCampaigns: '充值活动',
    marketingLottery: '营销抽奖',
    lottery: '抽奖',
  },
} as const
