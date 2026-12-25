export type Theme = 'auto' | 'light' | 'dark'

const system = matchMedia('(prefers-color-scheme: dark)')

class ThemeStore {
  choice = $state<Theme>('auto')
  systemDark = $state(system.matches)
  dark = $derived(this.choice === 'auto' ? this.systemDark : this.choice === 'dark')

  constructor() {
    system.addEventListener('change', (e) => (this.systemDark = e.matches))
  }

  /** The copy in localStorage lets theme-boot.js paint the right colours at once next time. */
  set(choice: string) {
    this.choice = choice === 'light' || choice === 'dark' ? choice : 'auto'
    localStorage.setItem('theme', this.choice)
  }
}

export const theme = new ThemeStore()
