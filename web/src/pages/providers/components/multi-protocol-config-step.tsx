import commandCodeLogo from '@/assets/icons/commandcode.svg';
import { useRef, useState } from 'react';
import { ChevronLeft, Key, Check, Eye, EyeOff } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import {
  useCreateProvider,
  useUpdateProvider,
  useCreateModelMapping,
  useDeleteModelMapping,
  useUpdateModelMapping,
} from '@/hooks/queries';
import type { CreateProviderData } from '@/lib/transport';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui';
import { PageHeader } from '@/components/layout/page-header';
import { useProviderNavigation } from '../hooks/use-provider-navigation';
import zhipuLogo from '@/assets/icons/zhipu.svg';
import { OpenRouterModelMappings } from './openrouter-model-mappings';
import {
  normalizeMaxConcurrency,
  ProviderMaxConcurrencyField,
} from './provider-max-concurrency-field';

export function MultiProtocolConfigStep({ type }: { type: 'zai' | 'commandcode' }) {
  const { t } = useTranslation();
  const { goToSelectType, goToProviders } = useProviderNavigation();
  const updateProvider = useUpdateProvider();
  const deleteMapping = useDeleteModelMapping();
  const updateMapping = useUpdateModelMapping();
  const createProvider = useCreateProvider();
  const createModelMapping = useCreateModelMapping();

  const [name, setName] = useState(type === 'zai' ? 'z.ai' : 'Command Code');
  const [apiKey, setApiKey] = useState('');
  const [showApiKey, setShowApiKey] = useState(false);
  const [plan, setPlan] = useState<'coding' | 'api'>('coding');
  const [claudeEnabled, setClaudeEnabled] = useState(true);
  const [openaiEnabled, setOpenaiEnabled] = useState(true);
  const [codexEnabled, setCodexEnabled] = useState(true);
  const [modelMapping, setModelMapping] = useState<Record<string, string>>({});
  const [disableErrorCooldown, setDisableErrorCooldown] = useState(false);
  const [maxConcurrency, setMaxConcurrency] = useState(0);
  const [blackBox, setBlackBox] = useState(false);
  const [saving, setSaving] = useState(false);
  const [saveStatus, setSaveStatus] = useState<'idle' | 'success' | 'error'>('idle');
  // Survive retries after a mid-save failure: once the provider is created it must
  // never be created again (that spawns a duplicate), and already-committed model
  // mappings must not be re-inserted. Refs, not state — these are save-attempt
  // bookkeeping, not render inputs.
  const createdProviderIdRef = useRef<number | null>(null);
  const submittedMappingsRef = useRef(new Map<string, { id: number; target: string }>());
  const [locked, setLocked] = useState(false);

  const supportedClientTypes: ('claude' | 'openai' | 'codex')[] = [
    ...(claudeEnabled ? (['claude'] as const) : []),
    ...(openaiEnabled ? (['openai'] as const) : []),
    ...(codexEnabled ? (['codex'] as const) : []),
  ];

  const isValid = () =>
    name.trim() !== '' && apiKey.trim() !== '' && supportedClientTypes.length > 0;

  const handleSave = async () => {
    if (!isValid()) return;

    setSaving(true);
    setSaveStatus('idle');

    try {
      const data: CreateProviderData = {
        type,
        name: name.trim(),
        logo: type === 'zai' ? zhipuLogo : commandCodeLogo,
        maxConcurrency: normalizeMaxConcurrency(maxConcurrency),
        config: {
          disableErrorCooldown,
          ...(type === 'zai'
            ? { zai: { apiKey: apiKey.trim(), plan } }
            : { commandcode: { apiKey: apiKey.trim() } }),
        },
        supportedClientTypes,
        excludeFromExport: blackBox,
        blackBox,
      };

      let providerId = createdProviderIdRef.current;
      if (providerId == null) {
        const provider = await createProvider.mutateAsync(data);
        providerId = provider.id;
        createdProviderIdRef.current = provider.id;
      } else if (!locked) {
        await updateProvider.mutateAsync({ id: providerId, data });
      }
      setLocked(blackBox);

      const submitted = submittedMappingsRef.current;
      for (const [pattern, mapping] of submitted) {
        if (Object.hasOwn(modelMapping, pattern)) continue;
        await deleteMapping.mutateAsync(mapping.id);
        submitted.delete(pattern);
      }
      for (const [pattern, target] of Object.entries(modelMapping)) {
        const existing = submitted.get(pattern);
        if (existing?.target === target) continue;
        const mapping = existing
          ? await updateMapping.mutateAsync({ id: existing.id, data: { pattern, target } })
          : await createModelMapping.mutateAsync({
              scope: 'provider',
              providerID: providerId,
              pattern,
              target,
            });
        submitted.set(pattern, { id: mapping.id, target });
      }

      setSaveStatus('success');
      goToProviders();
    } catch (error) {
      console.error('Failed to create provider:', error);
      setSaveStatus('error');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="flex flex-col h-full">
      <PageHeader
        icon={<ChevronLeft className="cursor-pointer" onClick={goToSelectType} />}
        title={t(`addProvider.${type}.name`)}
        description={t(`addProvider.${type}.description`)}
      >
        <Button onClick={goToProviders} variant="secondary">
          {t('common.cancel')}
        </Button>
        <Button onClick={handleSave} disabled={saving || !isValid()} variant="default">
          {saving ? (
            t('common.saving')
          ) : saveStatus === 'success' ? (
            <>
              <Check size={14} /> {t('common.saved')}
            </>
          ) : (
            t('provider.create')
          )}
        </Button>
      </PageHeader>

      <div className="flex-1 overflow-y-auto p-6">
        <div inert={saving} className="mx-auto max-w-7xl space-y-8">
          {/* Basic Info */}
          <div inert={locked} className="space-y-6">
            <h3 className="text-lg font-semibold text-text-primary border-b border-border pb-2">
              {t('provider.basicInfo')}
            </h3>
            <div className="grid gap-6">
              <div>
                <label className="text-sm font-medium text-text-primary block mb-2">
                  {t('provider.displayName')}
                </label>
                <Input
                  type="text"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder={type === 'zai' ? 'z.ai' : 'Command Code'}
                  className="w-full"
                />
              </div>

              <ProviderMaxConcurrencyField value={maxConcurrency} onChange={setMaxConcurrency} />

              <div>
                <label className="text-sm font-medium text-foreground block mb-2">
                  <div className="flex items-center gap-2">
                    <Key size={14} />
                    <span>{t(`addProvider.${type}.apiKey`)}</span>
                  </div>
                </label>
                <div className="relative">
                  <Input
                    type={showApiKey ? 'text' : 'password'}
                    value={apiKey}
                    onChange={(e) => setApiKey(e.target.value)}
                    placeholder="••••••••"
                    className="w-full pr-10 font-mono"
                  />
                  <button
                    type="button"
                    onClick={() => setShowApiKey(!showApiKey)}
                    className="absolute right-2 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground transition-colors"
                    tabIndex={-1}
                    aria-label={showApiKey ? t('common.hide') : t('common.show')}
                  >
                    {showApiKey ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                  </button>
                </div>
                <p className="text-xs text-muted-foreground mt-1">
                  {t(`addProvider.${type}.apiKeyHint`)}
                </p>
              </div>
            </div>
          </div>

          {type === 'zai' && (
            <div inert={locked} className="space-y-6">
              <h3 className="text-lg font-semibold text-text-primary border-b border-border pb-2">
                {t(`addProvider.${type}.planTitle`)}
              </h3>
              <div className="grid gap-3 sm:grid-cols-2">
                {(['coding', 'api'] as const).map((option) => (
                  <button
                    key={option}
                    type="button"
                    onClick={() => setPlan(option)}
                    className={`text-left p-4 rounded-xl border transition-colors ${
                      plan === option
                        ? 'border-provider-zai bg-provider-zai/10'
                        : 'border-border bg-card hover:border-provider-zai/50'
                    }`}
                  >
                    <div className="text-sm font-medium text-foreground">
                      {t(`addProvider.zai.plan_${option}`)}
                    </div>
                    <p className="text-xs text-muted-foreground mt-1">
                      {t(`addProvider.zai.plan_${option}Desc`)}
                    </p>
                  </button>
                ))}
              </div>
              <p className="text-xs text-muted-foreground">{t(`addProvider.${type}.planHint`)}</p>
            </div>
          )}
          <div inert={locked} className="space-y-6">
            <h3 className="text-lg font-semibold text-text-primary border-b border-border pb-2">
              {t(`addProvider.${type}.clientsTitle`)}
            </h3>
            <div className="flex items-center justify-between p-4 bg-card border border-border rounded-xl">
              <div className="pr-4">
                <div className="text-sm font-medium text-foreground capitalize">claude</div>
                <p className="text-xs text-muted-foreground mt-1">
                  {t(`addProvider.${type}.clientClaudeDesc`)}
                </p>
              </div>
              <Switch
                checked={claudeEnabled}
                onCheckedChange={setClaudeEnabled}
                aria-label="claude"
              />
            </div>
            <div className="flex items-center justify-between p-4 bg-card border border-border rounded-xl">
              <div className="pr-4">
                <div className="text-sm font-medium text-foreground capitalize">openai</div>
                <p className="text-xs text-muted-foreground mt-1">
                  {t(`addProvider.${type}.clientOpenaiDesc`)}
                </p>
              </div>
              <Switch
                checked={openaiEnabled}
                onCheckedChange={setOpenaiEnabled}
                aria-label="openai"
              />
            </div>
            <div className="flex items-center justify-between p-4 bg-card border border-border rounded-xl">
              <div className="pr-4">
                <div className="text-sm font-medium text-foreground capitalize">codex</div>
                <p className="text-xs text-muted-foreground mt-1">
                  {t(`addProvider.${type}.clientCodexDesc`)}
                </p>
              </div>
              <Switch checked={codexEnabled} onCheckedChange={setCodexEnabled} aria-label="codex" />
            </div>
            {supportedClientTypes.length === 0 && (
              <p className="text-xs text-error">{t(`addProvider.${type}.clientRequired`)}</p>
            )}
          </div>

          {/* Model Mappings */}
          <OpenRouterModelMappings mappings={modelMapping} onChange={setModelMapping} />

          {/* Error Cooldown */}
          <div inert={locked} className="space-y-6">
            <h3 className="text-lg font-semibold text-text-primary border-b border-border pb-2">
              {t('provider.errorCooldownTitle')}
            </h3>
            <div className="flex items-center justify-between p-4 bg-card border border-border rounded-xl">
              <div className="pr-4">
                <div className="text-sm font-medium text-foreground">
                  {t('provider.disableErrorCooldown')}
                </div>
                <p className="text-xs text-muted-foreground mt-1">
                  {t('provider.disableErrorCooldownDesc')}
                </p>
              </div>
              <Switch checked={disableErrorCooldown} onCheckedChange={setDisableErrorCooldown} />
            </div>
          </div>

          {/* Visibility */}
          <div inert={locked} className="space-y-6">
            <h3 className="text-lg font-semibold text-text-primary border-b border-border pb-2">
              {t('provider.visibilityAndExport')}
            </h3>
            <div className="flex items-center justify-between p-4 bg-card border border-border rounded-xl">
              <div className="pr-4">
                <div className="text-sm font-medium text-foreground">{t('provider.blackBox')}</div>
                <p className="text-xs text-muted-foreground mt-1">{t('provider.blackBoxDesc')}</p>
              </div>
              <Switch checked={blackBox} onCheckedChange={setBlackBox} />
            </div>
          </div>

          {saveStatus === 'error' && (
            <div className="p-4 bg-error/10 border border-error/30 rounded-lg text-sm text-error flex items-center gap-2">
              <div className="w-1.5 h-1.5 rounded-full bg-error" />
              {t('provider.createError')}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
