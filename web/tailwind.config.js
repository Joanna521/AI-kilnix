/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{vue,ts,tsx}'],
  theme: {
    extend: {
      colors: {
        kilnix: {
          bg: '#0f172a',
          panel: '#1e293b',
          border: '#334155',
          accent: '#818cf8',
          pink: '#f472b6',
          cyan: '#22d3ee',
          green: '#22c55e',
          red: '#ef4444'
        }
      }
    }
  },
  plugins: []
}
