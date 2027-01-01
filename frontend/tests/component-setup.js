import { readFileSync } from 'node:fs';
import { compileScript, parse } from '@vue/compiler-sfc';
import { computed, reactive, ref, watch } from 'vue';
import { formatLocalDate, getMonthRange, startOfMonth } from '../src/utils/month.js';
import { centsToDecimalString, formatCurrencyFromCents, getCurrencySymbol } from '../src/utils/currency.js';
import { DEFAULT_LOCALE, SUPPORTED_LOCALES, currentLocale, formatDisplayDate, formatMonthYear, formatShortMonthYear, getLocale, setLocale, t } from '../src/utils/i18n.js';

// Exercise the compiled component setup with an isolated Wails bridge.
export function setupComponent(file, bindings, props = {}, emit = () => {}) {
  const { descriptor } = parse(readFileSync(new URL(file, import.meta.url), 'utf8'));
  const compiled = compileScript(descriptor, { id: file });
  const imports = Object.fromEntries(Object.keys(compiled.imports).map(name => [name, {}]));
  Object.assign(imports, {
    computed, reactive, ref, watch, onMounted: () => {}, onUnmounted: () => {},
    formatLocalDate, getMonthRange, startOfMonth, centsToDecimalString, formatCurrencyFromCents, getCurrencySymbol,
    DEFAULT_LOCALE, SUPPORTED_LOCALES, currentLocale, formatDisplayDate, formatMonthYear, formatShortMonthYear, getLocale, setLocale, t,
  }, bindings);
  const source = compiled.content
    .replace(/^import\s+[\s\S]*?\s+from\s+['"][^'"\r\n]+['"];?\r?$/gm, '')
    .replace('export default', 'return');
  const component = new Function(...Object.keys(imports), source)(...Object.values(imports));
  return component.setup(props, { expose() {}, emit });
}
