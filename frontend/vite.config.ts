import {defineConfig} from 'vite'
import react from '@vitejs/plugin-react'

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react()],
  // The app runs in the system webview, which on an older Mac is an older Safari.
  build: { target: 'safari14', rolldownOptions: { input: ['index.html', 'phone.html'] } }
})
