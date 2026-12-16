// Builds web/static/css/tailwind.css. Run `npm run build:css` after changing
// classes in templates or scripts, and commit the result.
/** @type {import('tailwindcss').Config} */
module.exports = {
  content: [
    './templates/**/*.html',
    './web/static/js/**/*.js',
    '!./web/static/js/lib/**',
  ],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        primary: '#3b82f6',
        success: '#10b981',
        warning: '#f59e0b',
        danger: '#ef4444',
      },
    },
  },
  plugins: [],
};
