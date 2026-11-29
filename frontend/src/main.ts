import { mount } from 'svelte';
import App from './App.svelte';
import '@fontsource-variable/manrope/index.css';
import './styles/index.css';

mount(App, { target: document.getElementById('app')! });
console.info('Gov AI frontend loaded');
