import type { Theme } from 'vitepress';
import DefaultTheme from 'vitepress/theme';
import HomeManual from './HomeManual.vue';
import ManualDirectory from './ManualDirectory.vue';
import './custom.css';

export default {
  extends: DefaultTheme,
  enhanceApp({ app }) {
    app.component('HomeManual', HomeManual);
    app.component('ManualDirectory', ManualDirectory);
  },
} satisfies Theme;
