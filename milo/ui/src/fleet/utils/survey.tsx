import { AuthState } from '@/common/api/auth_state';

const isValidCfg = (cfg: HaTSConfig) => {
  return cfg.productId !== '' && cfg.apiKey !== '' && cfg.triggerId !== '';
};

export const requestSurvey = (cfg: HaTSConfig, auth: AuthState) => {
  if (auth.identity === '' || !window.help.service.Lazy || !isValidCfg(cfg)) {
    return;
  }
  const hats = window.help.service.Lazy.create(cfg.productId, {
    apiKey: cfg.apiKey,
    locale: 'en',
  });
  const callback = (requestSurveyCallbackParam) => {
    if (!requestSurveyCallbackParam.surveyData) {
      return;
    }
    hats.presentSurvey({
      surveyData: requestSurveyCallbackParam.surveyData,
      colorScheme: 1, // 1 for light, 2 for dark
      authuser: auth.identity,
      customZIndex: 10000, // Set a high z-index
    });
  };
  hats.requestSurvey({
    triggerId: cfg.triggerId,
    callback: callback,
    authuser: auth.identity,
    enableTestingMode: import.meta.env.DEV, // Set to false for production
  });
};
