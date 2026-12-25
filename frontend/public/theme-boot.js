(function () {
  var t = null
  try {
    t = localStorage.getItem('theme')
  } catch (e) {
    // Storage can be switched off; the system's choice is used.
  }
  if (t !== 'light' && t !== 'dark') t = matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
  document.documentElement.setAttribute('data-bs-theme', t)
})()
