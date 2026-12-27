import { readFileSync } from 'node:fs';
import { compileScript, parse } from '@vue/compiler-sfc';
import { computed, reactive, ref, watch } from 'vue';
import { getMonthRange, startOfMonth } from '../src/utils/month.js';
import { formatCurrencyFromCents, getCurrencySymbol } from '../src/utils/currency.js';

// Exercise the compiled component setup with an isolated Wails bridge.
export function setupComponent(file, bindings, props = {}, emit = () => {}) {
  const { descriptor } = parse(readFileSync(new URL(file, import.meta.url), 'utf8'));
  const compiled = compileScript(descriptor, { id: file });
  const imports = Object.fromEntries(Object.keys(compiled.imports).map(name => [name, {}]));
  Object.assign(imports, { computed, reactive, ref, watch, onMounted: () => {}, onUnmounted: () => {}, getMonthRange, startOfMonth, formatCurrencyFromCents, getCurrencySymbol }, bindings);
  const source = compiled.content
    .replace(/^import\s+[\s\S]*?\s+from\s+['"][^'"\r\n]+['"];?\r?$/gm, '')
    .replace('export default', 'return');
  const component = new Function(...Object.keys(imports), source)(...Object.values(imports));
  return component.setup(props, { expose() {}, emit });
}
