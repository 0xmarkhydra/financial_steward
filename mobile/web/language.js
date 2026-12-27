function savedLanguage() {
  try {
    // shared_preferences stores the choice as a JSON string.
    return JSON.parse(localStorage.getItem('flutter.cu.language'));
  } catch (_) {
    return null;
  }
}
function updateDocumentLanguage() {
  document.documentElement.lang = [savedLanguage(), ...navigator.languages]
    .filter(tag => typeof tag === 'string')
    .map(tag => tag.split('-')[0].toLowerCase())
    .find(code => ['vi', 'en', 'zh', 'ru'].includes(code)) || 'vi';
}
updateDocumentLanguage();
window.addEventListener('languagechange', updateDocumentLanguage);
