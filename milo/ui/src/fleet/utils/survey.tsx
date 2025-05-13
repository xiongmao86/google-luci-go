export const showSurvey = () => {
  if (!window.help.service.Lazy) return;

  // TODO: Ensure env vars are defined
  const hats = window.help.service.Lazy.create(
    import.meta.env.VITE_HATS_LISTNR_PRODUCT_ID,
    {
      apiKey: import.meta.env.VITE_HATS_API_KEY,
      locale: 'en',
    },
  );
  const callback = (requestSurveyCallbackParam) => {
    if (!requestSurveyCallbackParam.surveyData) {
      return;
    }
    hats.presentSurvey({
      surveyData: requestSurveyCallbackParam.surveyData,
      colorScheme: 1, // 1 for light, 2 for dark
      authuser: 0, // TODO: Set correct user info
      customZIndex: 10000, // Set a high z-index
    });
  };
  hats.requestSurvey({
    triggerId: import.meta.env.VITE_HATS_TRIGGER_ID,
    callback: callback,
    authuser: 0, // TODO: Set correct user info
    enableTestingMode: import.meta.env.DEV, // Set to false for production
  });
};
