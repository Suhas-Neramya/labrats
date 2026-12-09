import { mount } from 'svelte';
import App from './App.svelte';
import '@fontsource-variable/manrope/index.css';
import './styles/index.css';

console.info('Gov AI frontend loaded');

const target = document.getElementById('app')!;
if (import.meta.env.DEV && /^\/a2ui\/?$/.test(window.location.pathname)) {
  void import('./dev/A2UIGallery.svelte').then(({ default: A2UIGallery }) => {
    mount(A2UIGallery, { target });
  });
} else {
  mount(App, { target });
}
