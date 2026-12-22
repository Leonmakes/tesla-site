// Runs before first paint so a saved appearance never flashes the default one.
(function () {
  var names = ['pixel', 'real', 'island', 'cake'], pick = null;
  try {
    pick = new URLSearchParams(location.search).get('skin');
    if (names.indexOf(pick) < 0) pick = localStorage.getItem('skin');
    else localStorage.setItem('skin', pick);
  } catch (e) { /* storage may be blocked; the default still works */ }
  if (names.indexOf(pick) >= 0) document.documentElement.dataset.skin = pick;
})();
