import {
  Server,
  Wand2,
  Layers,
  Grid3X3,
  CheckCircle2,
  FilePlus,
  Cloud,
  Code2,
  Sparkles,
  ChevronLeft,
  Bot,
  Network,
  Boxes,
  Film,
} from 'lucide-react';
import { quickTemplates, PROVIDER_TYPE_CONFIGS, type ProviderFormData } from '../types';
import openrouterLogo from '@/assets/icons/openrouter.svg';
import commandCodeLogo from '@/assets/icons/commandcode.svg';
import zhipuLogo from '@/assets/icons/zhipu.svg';
import { Button } from '@/components/ui';
import { PageHeader } from '@/components/layout/page-header';
import { useTranslation } from 'react-i18next';
import { useProviderForm } from '../context/provider-form-context';
import { useProviderNavigation } from '../hooks/use-provider-navigation';

export function SelectTypeStep() {
  const { formData, updateFormData } = useProviderForm();
  const { goToCustomConfig, goToProviderConfig, goToProviders } = useProviderNavigation();
  const { t } = useTranslation();

  const handleSelectType = (type: ProviderFormData['type']) => {
    updateFormData({ type });
    goToProviderConfig(type);
  };

  const handleApplyTemplate = (templateId: string) => {
    const template = quickTemplates.find((t) => t.id === templateId);
    if (template) {
      const updatedClients = formData.clients.map((client) => {
        const isSupported = template.supportedClients.includes(client.id);
        const baseURL = template.clientBaseURLs[client.id] || '';
        return { ...client, enabled: isSupported, urlOverride: baseURL };
      });

      updateFormData({
        selectedTemplate: templateId,
        name: template.name,
        backend: 'http',
        clients: updatedClients,
        modelMappings: template.modelMappings,
        logo: template.logoUrl,
      });

      goToCustomConfig();
    }
  };
  // 计算可见的 provider 数量
  const visibleProviderCount = Object.values(PROVIDER_TYPE_CONFIGS).filter((c) => !c.hidden).length;
  const gridCols = visibleProviderCount <= 2 ? 'md:grid-cols-2' : 'md:grid-cols-3';

  return (
    <div className="flex flex-col h-full">
      <PageHeader
        icon={<ChevronLeft className="cursor-pointer" onClick={goToProviders} />}
        title={t('addProvider.title')}
        description={t('addProvider.subtitle')}
      />

      <div className="flex-1 overflow-y-auto p-4 sm:p-6">
        <div className="max-w-7xl mx-auto space-y-6 sm:space-y-8 lg:space-y-10">
          {/* Section: Service Provider */}
          <div className="space-y-3 sm:space-y-4">
            <h3 className="text-base sm:text-lg font-semibold text-foreground border-b border-border/60 pb-2.5">
              1. {t('addProvider.chooseProvider')}
            </h3>
            <div className={`grid grid-cols-1 ${gridCols} gap-4 items-start`}>
              <Button
                onClick={() => handleSelectType('workbuddy-ai')}
                variant="ghost"
                className="h-auto w-full rounded-xl border border-border bg-card p-5 text-left hover:bg-muted"
              >
                <Bot className="mr-4 size-6 shrink-0 text-provider-workbuddy-ai" />
                <div className="min-w-0 flex-1">
                  <h3 className="font-semibold">{t('addProvider.workbuddyAI.name')}</h3>
                  <p className="text-sm text-muted-foreground whitespace-normal">
                    {t('addProvider.workbuddyAI.description')}
                  </p>
                </div>
              </Button>
              <Button
                onClick={() => handleSelectType('antigravity')}
                variant="ghost"
                className={`group p-0 rounded-xl border text-left h-auto w-full overflow-hidden transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 ${
                  formData.type === 'antigravity'
                    ? 'border-provider-antigravity bg-provider-antigravity/10 shadow-sm'
                    : 'border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm'
                }`}
              >
                <div className="p-4 sm:p-5 flex items-center gap-3 sm:gap-4 min-w-0 w-full">
                  <div className="size-10 sm:size-11 md:size-12 rounded-lg bg-provider-antigravity/15 flex items-center justify-center shrink-0 transition-transform duration-200 group-hover:scale-105">
                    <Wand2 className="size-5 md:size-6 text-provider-antigravity" />
                  </div>

                  <div className="flex-1 min-w-0 space-y-1">
                    <h3 className="text-sm sm:text-base font-semibold text-foreground leading-tight truncate">
                      {t('addProvider.antigravity.name')}
                    </h3>
                    <p className="text-xs sm:text-sm text-muted-foreground leading-relaxed line-clamp-2">
                      {t('addProvider.antigravity.description')}
                    </p>
                  </div>

                  {formData.type === 'antigravity' && (
                    <CheckCircle2 className="size-5 text-provider-antigravity shrink-0 self-center animate-in zoom-in-50 duration-200" />
                  )}
                </div>
              </Button>

              {!PROVIDER_TYPE_CONFIGS.kiro.hidden && (
                <Button
                  onClick={() => handleSelectType('kiro')}
                  variant="ghost"
                  className={`group p-0 rounded-lg border text-left transition-all h-auto w-full ${
                    formData.type === 'kiro'
                      ? 'border-provider-kiro bg-provider-kiro/10'
                      : 'border-border bg-card hover:bg-muted'
                  }`}
                >
                  <div className="p-5 flex items-center gap-4">
                    <div className="w-12 h-12 rounded-md bg-provider-kiro/15 flex items-center justify-center shrink-0">
                      <Cloud size={24} className="text-provider-kiro" />
                    </div>

                    <div className="flex-1 min-w-0">
                      <h3 className="text-headline font-semibold text-foreground mb-1">
                        {t('addProvider.kiro.name')}
                      </h3>
                      <p className="text-caption text-muted-foreground">
                        {t('addProvider.kiro.description')}
                      </p>
                    </div>

                    {formData.type === 'kiro' && (
                      <CheckCircle2 size={20} className="text-provider-kiro shrink-0" />
                    )}
                  </div>
                </Button>
              )}

              {!PROVIDER_TYPE_CONFIGS.codex.hidden && (
                <Button
                  onClick={() => handleSelectType('codex')}
                  variant="ghost"
                  className={`group p-0 rounded-xl border text-left h-auto w-full overflow-hidden transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 ${
                    formData.type === 'codex'
                      ? 'border-provider-codex bg-provider-codex/10 shadow-sm'
                      : 'border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm'
                  }`}
                >
                  <div className="p-4 sm:p-5 flex items-center gap-3 sm:gap-4 min-w-0 w-full">
                    <div className="size-10 sm:size-11 md:size-12 rounded-lg bg-provider-codex/15 flex items-center justify-center shrink-0 transition-transform duration-200 group-hover:scale-105">
                      <Code2 className="size-5 md:size-6 text-provider-codex" />
                    </div>

                    <div className="flex-1 min-w-0 space-y-1">
                      <h3 className="text-sm sm:text-base font-semibold text-foreground leading-tight truncate">
                        {t('addProvider.codex.name', 'Codex')}
                      </h3>
                      <p className="text-xs sm:text-sm text-muted-foreground leading-relaxed line-clamp-2">
                        {t(
                          'addProvider.codex.description',
                          'OpenAI Codex with OAuth authentication',
                        )}
                      </p>
                    </div>

                    {formData.type === 'codex' && (
                      <CheckCircle2 className="size-5 text-provider-codex shrink-0 self-center animate-in zoom-in-50 duration-200" />
                    )}
                  </div>
                </Button>
              )}

              {!PROVIDER_TYPE_CONFIGS.claude.hidden && (
                <Button
                  onClick={() => handleSelectType('claude')}
                  variant="ghost"
                  className={`group p-0 rounded-xl border text-left h-auto w-full overflow-hidden transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 ${
                    formData.type === 'claude'
                      ? 'border-provider-claude bg-provider-claude/10 shadow-sm'
                      : 'border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm'
                  }`}
                >
                  <div className="p-4 sm:p-5 flex items-center gap-3 sm:gap-4 min-w-0 w-full">
                    <div className="size-10 sm:size-11 md:size-12 rounded-lg bg-provider-claude/15 flex items-center justify-center shrink-0 transition-transform duration-200 group-hover:scale-105">
                      <Sparkles className="size-5 md:size-6 text-provider-claude" />
                    </div>

                    <div className="flex-1 min-w-0 space-y-1">
                      <h3 className="text-sm sm:text-base font-semibold text-foreground leading-tight truncate">
                        {t('addProvider.claude.name', 'Claude')}
                      </h3>
                      <p className="text-xs sm:text-sm text-muted-foreground leading-relaxed line-clamp-2">
                        {t(
                          'addProvider.claude.description',
                          'Anthropic Claude with OAuth authentication',
                        )}
                      </p>
                    </div>

                    {formData.type === 'claude' && (
                      <CheckCircle2 className="size-5 text-provider-claude shrink-0 self-center animate-in zoom-in-50 duration-200" />
                    )}
                  </div>
                </Button>
              )}

              {!PROVIDER_TYPE_CONFIGS.bedrock.hidden && (
                <Button
                  onClick={() => handleSelectType('bedrock')}
                  variant="ghost"
                  className={`group p-0 rounded-xl border text-left h-auto w-full overflow-hidden transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 ${
                    formData.type === 'bedrock'
                      ? 'border-provider-bedrock bg-provider-bedrock/10 shadow-sm'
                      : 'border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm'
                  }`}
                >
                  <div className="p-4 sm:p-5 flex items-center gap-3 sm:gap-4 min-w-0 w-full">
                    <div className="size-10 sm:size-11 md:size-12 rounded-lg bg-provider-bedrock/15 flex items-center justify-center shrink-0 transition-transform duration-200 group-hover:scale-105">
                      <Cloud className="size-5 md:size-6 text-provider-bedrock" />
                    </div>

                    <div className="flex-1 min-w-0 space-y-1">
                      <h3 className="text-sm sm:text-base font-semibold text-foreground leading-tight truncate">
                        {t('addProvider.bedrock.name')}
                      </h3>
                      <p className="text-xs sm:text-sm text-muted-foreground leading-relaxed line-clamp-2">
                        {t('addProvider.bedrock.description')}
                      </p>
                    </div>

                    {formData.type === 'bedrock' && (
                      <CheckCircle2 className="size-5 text-provider-bedrock shrink-0 self-center animate-in zoom-in-50 duration-200" />
                    )}
                  </div>
                </Button>
              )}

              {!PROVIDER_TYPE_CONFIGS.openrouter.hidden && (
                <Button
                  onClick={() => handleSelectType('openrouter')}
                  variant="ghost"
                  className={`group p-0 rounded-xl border text-left h-auto w-full overflow-hidden transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 ${
                    formData.type === 'openrouter'
                      ? 'border-provider-openrouter bg-provider-openrouter/10 shadow-sm'
                      : 'border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm'
                  }`}
                >
                  <div className="p-4 sm:p-5 flex items-center gap-3 sm:gap-4 min-w-0 w-full">
                    <div className="size-10 sm:size-11 md:size-12 rounded-lg bg-provider-openrouter/15 flex items-center justify-center shrink-0 transition-transform duration-200 group-hover:scale-105">
                      <img
                        src={openrouterLogo}
                        alt="OpenRouter"
                        className="size-5 md:size-6 object-contain"
                      />
                    </div>

                    <div className="flex-1 min-w-0 space-y-1">
                      <h3 className="text-sm sm:text-base font-semibold text-foreground leading-tight truncate">
                        {t('addProvider.openrouter.name')}
                      </h3>
                      <p className="text-xs sm:text-sm text-muted-foreground leading-relaxed line-clamp-2">
                        {t('addProvider.openrouter.description')}
                      </p>
                    </div>

                    {formData.type === 'openrouter' && (
                      <CheckCircle2 className="size-5 text-provider-openrouter shrink-0 self-center animate-in zoom-in-50 duration-200" />
                    )}
                  </div>
                </Button>
              )}

              {!PROVIDER_TYPE_CONFIGS.commandcode.hidden && (
                <Button
                  onClick={() => handleSelectType('commandcode')}
                  variant="ghost"
                  className={`group p-0 rounded-xl border text-left h-auto w-full overflow-hidden transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 ${
                    formData.type === 'commandcode'
                      ? 'border-provider-commandcode bg-provider-commandcode/10 shadow-sm'
                      : 'border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm'
                  }`}
                >
                  <div className="p-4 sm:p-5 flex items-center gap-3 sm:gap-4 min-w-0 w-full">
                    <div className="size-10 sm:size-11 md:size-12 rounded-lg bg-provider-commandcode/15 flex items-center justify-center shrink-0 transition-transform duration-200 group-hover:scale-105">
                      <img src={commandCodeLogo} alt="Command Code" className="size-5 md:size-6 object-contain" />
                    </div>

                    <div className="flex-1 min-w-0 space-y-1">
                      <h3 className="text-sm sm:text-base font-semibold text-foreground leading-tight truncate">
                        {t('addProvider.commandcode.name')}
                      </h3>
                      <p className="text-xs sm:text-sm text-muted-foreground leading-relaxed line-clamp-2">
                        {t('addProvider.commandcode.description')}
                      </p>
                    </div>

                    {formData.type === 'commandcode' && (
                      <CheckCircle2 className="size-5 text-provider-commandcode shrink-0 self-center animate-in zoom-in-50 duration-200" />
                    )}
                  </div>
                </Button>
              )}

              {!PROVIDER_TYPE_CONFIGS.zai.hidden && (
                <Button
                  onClick={() => handleSelectType('zai')}
                  variant="ghost"
                  className={`group p-0 rounded-xl border text-left h-auto w-full overflow-hidden transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 ${
                    formData.type === 'zai'
                      ? 'border-provider-zai bg-provider-zai/10 shadow-sm'
                      : 'border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm'
                  }`}
                >
                  <div className="p-4 sm:p-5 flex items-center gap-3 sm:gap-4 min-w-0 w-full">
                    <div className="size-10 sm:size-11 md:size-12 rounded-lg bg-provider-zai/15 flex items-center justify-center shrink-0 transition-transform duration-200 group-hover:scale-105">
                      <img src={zhipuLogo} alt="z.ai" className="size-5 md:size-6 object-contain" />
                    </div>

                    <div className="flex-1 min-w-0 space-y-1">
                      <h3 className="text-sm sm:text-base font-semibold text-foreground leading-tight truncate">
                        {t('addProvider.zai.name')}
                      </h3>
                      <p className="text-xs sm:text-sm text-muted-foreground leading-relaxed line-clamp-2">
                        {t('addProvider.zai.description')}
                      </p>
                    </div>

                    {formData.type === 'zai' && (
                      <CheckCircle2 className="size-5 text-provider-zai shrink-0 self-center animate-in zoom-in-50 duration-200" />
                    )}
                  </div>
                </Button>
              )}

              {!PROVIDER_TYPE_CONFIGS.grok.hidden && (
                <Button
                  onClick={() => handleSelectType('grok')}
                  variant="ghost"
                  className={`group p-0 rounded-xl border text-left h-auto w-full overflow-hidden transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 ${
                    formData.type === 'grok'
                      ? 'border-provider-grok bg-provider-grok/10 shadow-sm'
                      : 'border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm'
                  }`}
                >
                  <div className="p-4 sm:p-5 flex items-center gap-3 sm:gap-4 min-w-0 w-full">
                    <div className="size-10 sm:size-11 md:size-12 rounded-lg bg-provider-grok/15 flex items-center justify-center shrink-0 transition-transform duration-200 group-hover:scale-105">
                      <Bot className="size-5 md:size-6 text-provider-grok" />
                    </div>

                    <div className="flex-1 min-w-0 space-y-1">
                      <h3 className="text-sm sm:text-base font-semibold text-foreground leading-tight truncate">
                        Grok
                      </h3>
                      <p className="text-xs sm:text-sm text-muted-foreground leading-relaxed line-clamp-2">
                        Import xAI OAuth JSON from CLIProxyAPI
                      </p>
                    </div>

                    {formData.type === 'grok' && (
                      <CheckCircle2 className="size-5 text-provider-grok shrink-0 self-center animate-in zoom-in-50 duration-200" />
                    )}
                  </div>
                </Button>
              )}

              <Button
                onClick={() => handleSelectType('custom')}
                variant="ghost"
                className={`group p-0 rounded-xl border text-left h-auto w-full overflow-hidden transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 ${
                  formData.type === 'custom'
                    ? 'border-provider-custom bg-provider-custom/10 shadow-sm'
                    : 'border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm'
                }`}
              >
                <div className="p-4 sm:p-5 flex items-center gap-3 sm:gap-4 min-w-0 w-full">
                  <div className="size-10 sm:size-11 md:size-12 rounded-lg bg-provider-custom/15 flex items-center justify-center shrink-0 transition-transform duration-200 group-hover:scale-105">
                    <Server className="size-5 md:size-6 text-provider-custom" />
                  </div>

                  <div className="flex-1 min-w-0 space-y-1">
                    <h3 className="text-sm sm:text-base font-semibold text-foreground leading-tight truncate">
                      {t('addProvider.custom.name')}
                    </h3>
                    <p className="text-xs sm:text-sm text-muted-foreground leading-relaxed line-clamp-2">
                      {t('addProvider.custom.description')}
                    </p>
                  </div>

                  {formData.type === 'custom' && (
                    <CheckCircle2 className="size-5 text-provider-custom shrink-0 self-center animate-in zoom-in-50 duration-200" />
                  )}
                </div>
              </Button>

              <Button
                onClick={() => handleSelectType('newapi')}
                variant="ghost"
                className={`group p-0 rounded-xl border text-left h-auto w-full overflow-hidden transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 ${
                  formData.type === 'newapi'
                    ? 'border-provider-newapi bg-provider-newapi/10 shadow-sm'
                    : 'border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm'
                }`}
              >
                <div className="p-4 sm:p-5 flex items-center gap-3 sm:gap-4 min-w-0 w-full">
                  <div className="size-10 sm:size-11 md:size-12 rounded-lg bg-provider-newapi/15 flex items-center justify-center shrink-0 transition-transform duration-200 group-hover:scale-105">
                    <Network className="size-5 md:size-6 text-provider-newapi" />
                  </div>

                  <div className="flex-1 min-w-0 space-y-1">
                    <h3 className="text-sm sm:text-base font-semibold text-foreground leading-tight truncate">
                      {t('addProvider.newapi.name')}
                    </h3>
                    <p className="text-xs sm:text-sm text-muted-foreground leading-relaxed line-clamp-2">
                      {t('addProvider.newapi.description')}
                    </p>
                  </div>

                  {formData.type === 'newapi' && (
                    <CheckCircle2 className="size-5 text-provider-newapi shrink-0 self-center animate-in zoom-in-50 duration-200" />
                  )}
                </div>
              </Button>

              <Button
                onClick={() => handleSelectType('ollama')}
                variant="ghost"
                className={`group p-0 rounded-xl border text-left h-auto w-full overflow-hidden transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 ${
                  formData.type === 'ollama'
                    ? 'border-provider-ollama bg-provider-ollama/10 shadow-sm'
                    : 'border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm'
                }`}
              >
                <div className="p-4 sm:p-5 flex items-center gap-3 sm:gap-4 min-w-0 w-full">
                  <div className="size-10 sm:size-11 md:size-12 rounded-lg bg-provider-ollama/15 flex items-center justify-center shrink-0 transition-transform duration-200 group-hover:scale-105">
                    <Boxes className="size-5 md:size-6 text-provider-ollama" />
                  </div>

                  <div className="flex-1 min-w-0 space-y-1">
                    <h3 className="text-sm sm:text-base font-semibold text-foreground leading-tight truncate">
                      {t('addProvider.ollama.name')}
                    </h3>
                    <p className="text-xs sm:text-sm text-muted-foreground leading-relaxed line-clamp-2">
                      {t('addProvider.ollama.description')}
                    </p>
                  </div>

                  {formData.type === 'ollama' && (
                    <CheckCircle2 className="size-5 text-provider-ollama shrink-0 self-center animate-in zoom-in-50 duration-200" />
                  )}
                </div>
              </Button>

              {!PROVIDER_TYPE_CONFIGS.fal.hidden && (
                <Button
                  onClick={() => handleSelectType('fal')}
                  variant="ghost"
                  className={`group p-0 rounded-xl border text-left h-auto w-full overflow-hidden transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 ${
                    formData.type === 'fal'
                      ? 'border-provider-fal bg-provider-fal/10 shadow-sm'
                      : 'border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm'
                  }`}
                >
                  <div className="p-4 sm:p-5 flex items-center gap-3 sm:gap-4 min-w-0 w-full">
                    <div className="size-10 sm:size-11 md:size-12 rounded-lg bg-provider-fal/15 flex items-center justify-center shrink-0 transition-transform duration-200 group-hover:scale-105">
                      <Film className="size-5 md:size-6 text-provider-fal" />
                    </div>

                    <div className="flex-1 min-w-0 space-y-1">
                      <h3 className="text-sm sm:text-base font-semibold text-foreground leading-tight truncate">
                        {t('addProvider.fal.name', { defaultValue: 'fal.ai' })}
                      </h3>
                      <p className="text-xs sm:text-sm text-muted-foreground leading-relaxed line-clamp-2">
                        {t('addProvider.fal.description', {
                          defaultValue: 'Image + video generation (fal.ai)',
                        })}
                      </p>
                    </div>

                    {formData.type === 'fal' && (
                      <CheckCircle2 className="size-5 text-provider-fal shrink-0 self-center animate-in zoom-in-50 duration-200" />
                    )}
                  </div>
                </Button>
              )}
            </div>
          </div>

          {/* Section: Templates (Custom only) */}
          {formData.type === 'custom' && (
            <div className="space-y-3 sm:space-y-4 animate-in fade-in slide-in-from-bottom-4 duration-300">
              <div className="flex items-center justify-between border-b border-border/60 pb-2.5">
                <h3 className="text-base sm:text-lg font-semibold text-foreground">
                  2. {t('addProvider.selectTemplate')}{' '}
                  <span className="text-muted-foreground font-normal text-sm ml-2">
                    {t('addProvider.optional')}
                  </span>
                </h3>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-3 sm:gap-4 items-start">
                {/* Empty Template Card */}
                <Button
                  onClick={goToCustomConfig}
                  variant="ghost"
                  className="text-left group p-0 rounded-xl border border-dashed h-full w-full min-h-36 sm:min-h-40 transition-all duration-200 border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2"
                >
                  <div className="p-4 sm:p-5 flex flex-col gap-3 sm:gap-4 h-full w-full">
                    <div className="flex items-center justify-between w-full">
                      <div className="size-9 sm:size-10 rounded-lg flex items-center justify-center overflow-hidden transition-all duration-200 group-hover:scale-105 bg-muted group-hover:bg-primary/10">
                        <FilePlus className="size-4 sm:size-5 text-muted-foreground group-hover:text-primary transition-colors" />
                      </div>
                    </div>

                    <div className="flex-1 space-y-1">
                      <h4 className="text-sm font-semibold text-foreground leading-tight truncate">
                        {t('addProvider.emptyTemplate')}
                      </h4>
                      <p className="text-xs text-muted-foreground leading-relaxed line-clamp-2">
                        {t('addProvider.startFromScratch')}
                      </p>
                    </div>
                  </div>
                </Button>

                {quickTemplates.map((template) => {
                  const Icon = template.icon === 'grid' ? Grid3X3 : Layers;
                  const isSelected = formData.selectedTemplate === template.id;
                  const templateName = template.nameKey ? t(template.nameKey) : template.name;
                  const templateDescription = template.descriptionKey
                    ? t(template.descriptionKey)
                    : template.description;

                  return (
                    <Button
                      key={template.id}
                      onClick={() => handleApplyTemplate(template.id)}
                      variant="ghost"
                      className={`group p-0 rounded-xl border text-left h-full w-full min-h-36 sm:min-h-40 transition-all duration-200 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 ${
                        isSelected
                          ? 'border-primary bg-primary/10 shadow-sm'
                          : 'border-border bg-card hover:bg-muted hover:border-accent/30 hover:shadow-sm'
                      }`}
                    >
                      <div className="p-4 sm:p-5 flex flex-col gap-3 sm:gap-4 h-full w-full">
                        <div className="flex items-center justify-between w-full">
                          <div
                            className={`size-9 sm:size-10 rounded-lg flex items-center justify-center overflow-hidden transition-all duration-200 group-hover:scale-105 ${
                              isSelected ? 'bg-primary/15' : 'bg-muted group-hover:bg-primary/10'
                            }`}
                          >
                            {template.logoUrl ? (
                              <img
                                src={template.logoUrl}
                                alt={templateName}
                                className="w-full h-full object-contain"
                              />
                            ) : (
                              <Icon
                                className={`size-4 sm:size-5 ${
                                  isSelected
                                    ? 'text-primary'
                                    : 'text-muted-foreground group-hover:text-primary transition-colors'
                                }`}
                              />
                            )}
                          </div>
                          {isSelected && (
                            <CheckCircle2 className="size-4 sm:size-[18px] text-primary animate-in zoom-in-50 duration-200" />
                          )}
                        </div>

                        <div className="flex-1 space-y-1">
                          <h4
                            className={`text-sm font-semibold leading-tight truncate transition-colors ${
                              isSelected ? 'text-primary' : 'text-foreground'
                            }`}
                          >
                            {templateName}
                          </h4>
                          <p className="text-xs text-muted-foreground leading-relaxed line-clamp-2">
                            {templateDescription}
                          </p>
                        </div>
                      </div>
                    </Button>
                  );
                })}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
