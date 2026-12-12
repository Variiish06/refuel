import './tokens.css';
import './base.css';
import './app.css';
import { mount } from 'svelte';
import App from './App.svelte';

mount(App, { target: document.getElementById('app')! });
// No service worker: *.exp.lab is plain HTTP, and iOS only allows service workers
// on secure origins (see PLATFORM_NOTES.md §4).
