import { mount } from 'svelte';
import './styles/tokens.gen.css';
import './styles/base.css';
import App from './App.svelte';
import { applyPrefs, readPrefs } from './ui/mode';

applyPrefs(document.documentElement, readPrefs(localStorage));

export default mount(App, { target: document.getElementById('app')! });
