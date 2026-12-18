import { act, createElement } from 'react';
import { createRoot } from 'react-dom/client';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Provider } from '@/lib/transport';
import { MultiProtocolConfigStep } from './multi-protocol-config-step';
import { MultiProtocolProviderView } from './multi-protocol-provider-view';

vi.mock('@/components/layout/page-header', () => ({
  PageHeader: ({ children }: { children: React.ReactNode }) => children,
}));
const create = vi.fn(),
  update = vi.fn(),
  insert = vi.fn(),
  change = vi.fn(),
  remove = vi.fn(),
  done = vi.fn();
vi.mock('@/hooks/queries', () => ({
  useCreateProvider: () => ({ mutateAsync: create }),
  useUpdateProvider: () => ({ mutateAsync: update }),
  useCreateModelMapping: () => ({ mutateAsync: insert }),
  useUpdateModelMapping: () => ({ mutateAsync: change }),
  useDeleteModelMapping: () => ({ mutateAsync: remove }),
}));
vi.mock('react-i18next', () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock('../hooks/use-provider-navigation', () => ({
  useProviderNavigation: () => ({ goToProviders: done }),
}));
vi.mock('./provider-model-mappings', () => ({ ProviderModelMappings: () => null }));
vi.mock('./provider-proxy-url-card', () => ({ ProviderProxyURLCard: () => null }));
vi.mock('./openrouter-model-mappings', () => ({
  OpenRouterModelMappings: ({
    onChange,
    mappings,
  }: {
    onChange: (v: Record<string, string>) => void;
    mappings: Record<string, string>;
  }) =>
    createElement(
      'button',
      {
        onClick: () =>
          onChange(
            mappings.a
              ? { b: 'new', c: 'keep', d: 'retry' }
              : { a: 'remove', b: 'old', c: 'keep', d: 'retry' },
          ),
      },
      'map',
    ),
}));

const host = document.createElement('div');
let root: ReturnType<typeof createRoot>;
beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  document.body.append(host);
  root = createRoot(host);
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.clearAllMocks();
});

function fill(type: string, value: string) {
  const input = host.querySelector('input[type="' + type + '"]')!;
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, value);
    input.dispatchEvent(new Event('input', { bubbles: true }));
  });
}
async function click(label: string) {
  const button = Array.from(host.querySelectorAll('button')).find(
    (b) => b.textContent?.trim() === label,
  )!;
  await act(async () => button.click());
}

it.each(['commandcode', 'zai'] as const)(
  'reconciles partial %s saves without duplicates',
  async (type) => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    create.mockResolvedValue({ id: 7 });
    insert
      .mockResolvedValueOnce({ id: 1 })
      .mockResolvedValueOnce({ id: 2 })
      .mockResolvedValueOnce({ id: 3 })
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValue({ id: 4 });
    change.mockResolvedValue({ id: 2 });
    act(() => root.render(createElement(MultiProtocolConfigStep, { type })));
    fill('password', ' dummy ');
    await click('map');
    await click('provider.create');
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({
        type,
        config: expect.objectContaining({
          [type]: type === 'zai' ? { apiKey: 'dummy', plan: 'coding' } : { apiKey: 'dummy' },
        }),
      }),
    );
    expect(done).not.toHaveBeenCalled();
    fill('text', 'renamed');
    await click('map');
    await click('provider.create');
    expect(create).toHaveBeenCalledTimes(1);
    expect(update).toHaveBeenCalledWith({
      id: 7,
      data: expect.objectContaining({ name: 'renamed' }),
    });
    expect(remove).toHaveBeenCalledWith(1);
    expect(change).toHaveBeenCalledWith({ id: 2, data: { pattern: 'b', target: 'new' } });
    expect(insert).toHaveBeenCalledTimes(5);
    expect(insert).toHaveBeenLastCalledWith({
      scope: 'provider',
      providerID: 7,
      pattern: 'd',
      target: 'retry',
    });
    expect(done).toHaveBeenCalledOnce();
  },
);

it.each(['commandcode', 'zai'])(
  'preserves %s settings on rename without replaying secrets',
  async (type) => {
    const common = {
      quotaEnabled: true,
      smartMappingRetryLimit: 4,
      proxyURL: 'http://proxy.invalid',
    };
    const provider = {
      id: 7,
      type,
      name: 'before',
      supportedClientTypes: ['openai'],
      config: { ...common, [type]: { apiKey: 'stored', plan: 'api' } },
    } as Provider;
    act(() =>
      root.render(
        createElement(MultiProtocolProviderView, { provider, onClose: vi.fn(), onDelete: vi.fn() }),
      ),
    );
    fill('text', 'after');
    await click('provider.saveChanges');
    expect(update.mock.calls[0][0].data).toMatchObject({
      name: 'after',
      supportedClientTypes: ['openai'],
      config: { ...common, [type]: type === 'zai' ? { apiKey: '', plan: 'api' } : { apiKey: '' } },
    });
  },
);

it('retries mappings without writing to a locked black box', async () => {
  vi.spyOn(console, 'error').mockImplementation(() => {});
  create.mockResolvedValue({ id: 8 });
  insert.mockRejectedValueOnce(new Error('offline')).mockResolvedValue({ id: 10 });
  act(() => root.render(createElement(MultiProtocolConfigStep, { type: 'commandcode' })));
  fill('password', 'dummy');
  await click('map');
  act(() =>
    Array.from(host.querySelectorAll<HTMLButtonElement>('[role="switch"]')).at(-1)!.click(),
  );
  await click('provider.create');
  expect(create).toHaveBeenCalledWith(
    expect.objectContaining({ blackBox: true, excludeFromExport: true }),
  );
  expect(host.querySelector('input[type="password"]')?.closest('[inert]')).toBeTruthy();
  await click('provider.create');
  expect(update).not.toHaveBeenCalled();
  expect(done).toHaveBeenCalledOnce();
});
