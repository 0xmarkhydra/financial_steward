function updateDocumentLanguage() {
  document.documentElement.lang = navigator.languages
    .map(tag => tag.split('-')[0].toLowerCase())
    .find(code => ['vi', 'en', 'zh', 'ru'].includes(code)) || 'vi';
}
updateDocumentLanguage();
window.addEventListener('languagechange', updateDocumentLanguage);
