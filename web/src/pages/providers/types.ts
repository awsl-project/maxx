import type { ClientType, DisguiseType, Provider, ReasoningPolicy } from '@/lib/transport';
import { getProviderColorVar } from '@/lib/theme';
import type { LucideIcon } from 'lucide-react';
import {
  Terminal,
  Wand2,
  Zap,
  Server,
  Mail,
  Globe,
  Code2,
  Sparkles,
  Cloud,
  Waypoints,
  Bot,
  Network,
  Boxes,
  Gem,
  Film,
} from 'lucide-react';
import duckcodingLogo from '@/assets/icons/duckcoding.gif';
import freeDuckLogo from '@/assets/icons/free-duck.gif';
import nvidiaLogo from '@/assets/icons/nvidia.svg';
import logo88code from '@/assets/icons/88code.svg';
import aicodemirrorLogo from '@/assets/icons/aicodemirror.png';
import zhipuLogo from '@/assets/icons/zhipu.svg';
import deepseekLogo from '@/assets/icons/deepseek.png';

// ===== Provider Type Configuration =====
// 通用的 Provider 类型配置，添加新类型只需在这里配置

export type ProviderTypeKey =
  | 'custom'
  | 'antigravity'
  | 'bedrock'
  | 'kiro'
  | 'codex'
  | 'claude'
  | 'openrouter'
  | 'commandcode'
  | 'zai'
  | 'workbuddy-ai'
  | 'grok'
  | 'newapi'
  | 'ollama'
  | 'fal';

export interface ProviderTypeConfig {
  key: ProviderTypeKey;
  label: string;
  icon: LucideIcon;
  color: string;
  // 是否使用邮箱作为显示信息（账号类型）
  isAccountBased: boolean;
  // 获取显示信息的函数
  getDisplayInfo: (provider: Provider) => string;
  // 是否在创建流程中隐藏
  hidden?: boolean;
}

// Provider 类型配置表
export const PROVIDER_TYPE_CONFIGS: Record<ProviderTypeKey, ProviderTypeConfig> = {
  antigravity: {
    key: 'antigravity',
    label: 'Antigravity',
    icon: Wand2,
    color: getProviderColorVar('antigravity'),
    isAccountBased: true,
    getDisplayInfo: (p) => p.config?.antigravity?.email || 'Unknown',
  },
  kiro: {
    key: 'kiro',
    label: 'Kiro',
    icon: Zap,
    color: getProviderColorVar('kiro'),
    isAccountBased: true,
    getDisplayInfo: (p) => p.config?.kiro?.email || 'Kiro Account',
    hidden: true,
  },
  codex: {
    key: 'codex',
    label: 'Codex',
    icon: Code2,
    color: getProviderColorVar('codex'),
    isAccountBased: true,
    getDisplayInfo: (p) => p.config?.codex?.email || 'Codex Account',
  },
  claude: {
    key: 'claude',
    label: 'Claude',
    icon: Sparkles,
    color: getProviderColorVar('claude'),
    isAccountBased: true,
    getDisplayInfo: (p) => p.config?.claude?.email || 'Claude Account',
  },
  bedrock: {
    key: 'bedrock',
    label: 'Bedrock',
    icon: Cloud,
    color: getProviderColorVar('bedrock'),
    isAccountBased: false,
    getDisplayInfo: (p) => {
      const region = p.config?.bedrock?.region || 'us-east-1';
      return `AWS Bedrock (${region})`;
    },
  },
  openrouter: {
    key: 'openrouter',
    label: 'OpenRouter',
    icon: Waypoints,
    color: getProviderColorVar('openrouter'),
    isAccountBased: false,
    getDisplayInfo: () => 'openrouter.ai',
  },
  commandcode: {
    key: 'commandcode',
    label: 'Command Code',
    icon: Terminal,
    color: getProviderColorVar('commandcode'),
    isAccountBased: false,
    getDisplayInfo: () => 'commandcode.ai',
  },
  zai: {
    key: 'zai',
    label: 'z.ai',
    icon: Gem,
    color: getProviderColorVar('zai'),
    isAccountBased: false,
    getDisplayInfo: () => 'z.ai · GLM',
  },
  'workbuddy-ai': {
    key: 'workbuddy-ai',
    label: 'WorkBuddy AI',
    icon: Bot,
    color: getProviderColorVar('workbuddy-ai'),
    isAccountBased: true,
    getDisplayInfo: (p) => p.config?.workbuddyAI?.uid || 'WorkBuddy AI',
  },
  grok: {
    key: 'grok',
    label: 'Grok',
    icon: Bot,
    color: getProviderColorVar('grok'),
    isAccountBased: true,
    getDisplayInfo: (p) => p.config?.grok?.email || 'Grok Account',
  },
  newapi: {
    key: 'newapi',
    label: 'New API',
    icon: Network,
    color: getProviderColorVar('newapi'),
    isAccountBased: false,
    getDisplayInfo: (p) => p.config?.custom?.baseURL || 'Not configured',
  },
  ollama: {
    key: 'ollama',
    label: 'Ollama',
    icon: Boxes,
    color: getProviderColorVar('ollama'),
    isAccountBased: false,
    getDisplayInfo: (p) => p.config?.custom?.baseURL || 'Not configured',
  },
  fal: {
    key: 'fal',
    label: 'fal.ai',
    icon: Film,
    color: getProviderColorVar('fal'),
    isAccountBased: false,
    getDisplayInfo: () => 'fal.ai · image + video',
  },
  custom: {
    key: 'custom',
    label: 'Custom',
    icon: Server,
    color: getProviderColorVar('custom'),
    isAccountBased: false,
    getDisplayInfo: (p) => {
      if (p.blackBox) return 'Black box';
      if (p.config?.custom?.baseURL) return p.config.custom.baseURL;
      for (const ct of p.supportedClientTypes || []) {
        const url = p.config?.custom?.clientBaseURL?.[ct];
        if (url) return url;
      }
      return 'Not configured';
    },
  },
};

export const PROVIDER_TYPE_ORDER = Object.keys(PROVIDER_TYPE_CONFIGS) as ProviderTypeKey[];

export function getKnownProviderTypeKey(type: string): ProviderTypeKey {
  return type in PROVIDER_TYPE_CONFIGS ? (type as ProviderTypeKey) : 'custom';
}

export function createProviderTypeGroups<T extends Pick<Provider, 'name' | 'type'>>(
  providers: readonly T[] | undefined,
): Record<ProviderTypeKey, T[]> {
  const groups = PROVIDER_TYPE_ORDER.reduce(
    (acc, typeKey) => {
      acc[typeKey] = [];
      return acc;
    },
    {} as Record<ProviderTypeKey, T[]>,
  );

  providers?.forEach((provider) => {
    groups[getKnownProviderTypeKey(provider.type)].push(provider);
  });

  for (const key of PROVIDER_TYPE_ORDER) {
    groups[key].sort((a, b) => a.name.localeCompare(b.name));
  }

  return groups;
}

// 获取 Provider 类型配置的辅助函数
export function getProviderTypeConfig(type: string): ProviderTypeConfig {
  return PROVIDER_TYPE_CONFIGS[type as ProviderTypeKey] || PROVIDER_TYPE_CONFIGS.custom;
}

// 获取显示图标（邮箱或 URL）
export function getDisplayIcon(type: string): LucideIcon {
  const config = getProviderTypeConfig(type);
  return config.isAccountBased ? Mail : Globe;
}

// 保留旧的导出以保持兼容性
export const ANTIGRAVITY_COLOR = PROVIDER_TYPE_CONFIGS.antigravity.color;
export const KIRO_COLOR = PROVIDER_TYPE_CONFIGS.kiro.color;
export const CODEX_COLOR = PROVIDER_TYPE_CONFIGS.codex.color;
export const CLAUDE_COLOR = PROVIDER_TYPE_CONFIGS.claude.color;
export const BEDROCK_COLOR = PROVIDER_TYPE_CONFIGS.bedrock.color;

// Model mapping for templates
export type TemplateModelMapping = {
  pattern: string; // e.g., '*claude*', '*sonnet*'
  target: string; // e.g., 'meta/llama-3.1-70b-instruct'
};

// Quick templates for Custom provider
export type QuickTemplate = {
  id: string;
  name: string;
  description: string;
  nameKey?: string; // i18n translation key for name
  descriptionKey?: string; // i18n translation key for description
  icon: 'grid' | 'layers';
  logoUrl?: string; // 可选的 logo 图片 URL
  supportedClients: ClientType[];
  clientBaseURLs: Partial<Record<ClientType, string>>;
  modelMappings?: TemplateModelMapping[]; // 可选的模型映射
};

export const quickTemplates: QuickTemplate[] = [
  {
    id: '88code',
    name: '88 Code',
    description: 'Claude + Codex + Gemini',
    nameKey: 'addProvider.templates.88code.name',
    descriptionKey: 'addProvider.templates.88code.description',
    icon: 'grid',
    logoUrl: logo88code,
    supportedClients: ['claude', 'codex', 'gemini'],
    clientBaseURLs: {
      claude: 'https://www.88code.ai/api',
      codex: 'https://88code.ai/openai/v1',
      gemini: 'https://www.88code.ai/gemini',
    },
  },
  {
    id: 'aicodemirror',
    name: 'AI Code Mirror',
    description: 'Claude + Codex + Gemini',
    nameKey: 'addProvider.templates.aicodemirror.name',
    descriptionKey: 'addProvider.templates.aicodemirror.description',
    icon: 'layers',
    logoUrl: aicodemirrorLogo,
    supportedClients: ['claude', 'codex', 'gemini'],
    clientBaseURLs: {
      claude: 'https://api.aicodemirror.com/api/claudecode',
      codex: 'https://api.aicodemirror.com/api/codex/backend-api/codex',
      gemini: 'https://api.aicodemirror.com/api/gemini',
    },
  },
  {
    id: 'duckcoding',
    name: 'DuckCoding',
    description: 'Claude + Codex + Gemini',
    nameKey: 'addProvider.templates.duckcoding.name',
    descriptionKey: 'addProvider.templates.duckcoding.description',
    icon: 'grid',
    logoUrl: duckcodingLogo,
    supportedClients: ['claude', 'codex', 'gemini'],
    clientBaseURLs: {
      claude: 'https://api.duckcoding.ai',
      codex: 'https://api.duckcoding.ai/v1',
      gemini: 'https://api.duckcoding.ai',
    },
  },
  {
    id: 'freeduck',
    name: 'Free Duck',
    description: 'Claude',
    nameKey: 'addProvider.templates.freeduck.name',
    descriptionKey: 'addProvider.templates.freeduck.description',
    icon: 'grid',
    logoUrl: freeDuckLogo,
    supportedClients: ['claude'],
    clientBaseURLs: {
      claude: 'https://free.duckcoding.ai',
    },
  },
  {
    id: 'nvidia',
    name: 'NVIDIA',
    description: 'OpenAI',
    nameKey: 'addProvider.templates.nvidia.name',
    descriptionKey: 'addProvider.templates.nvidia.description',
    icon: 'layers',
    logoUrl: nvidiaLogo,
    supportedClients: ['openai'],
    clientBaseURLs: {
      openai: 'https://integrate.api.nvidia.com/v1',
    },
    modelMappings: [{ pattern: '*', target: 'minimaxai/minimax-m2.1' }],
  },
  {
    id: 'zhipu',
    name: '智谱 AI',
    description: 'Claude + OpenAI',
    nameKey: 'addProvider.templates.zhipu.name',
    descriptionKey: 'addProvider.templates.zhipu.description',
    icon: 'grid',
    logoUrl: zhipuLogo,
    supportedClients: ['claude', 'openai'],
    clientBaseURLs: {
      claude: 'https://open.bigmodel.cn/api/anthropic',
      openai: 'https://open.bigmodel.cn/api/paas/v4',
    },
  },
  {
    id: 'deepseek',
    name: 'DeepSeek',
    description: 'Claude + OpenAI',
    nameKey: 'addProvider.templates.deepseek.name',
    descriptionKey: 'addProvider.templates.deepseek.description',
    icon: 'grid',
    logoUrl: deepseekLogo,
    supportedClients: ['claude', 'openai'],
    clientBaseURLs: {
      claude: 'https://api.deepseek.com/anthropic',
      openai: 'https://api.deepseek.com',
    },
  },
];

// Client config
export type CustomBackend = 'http' | 'ollama';

export type ClientConfig = {
  id: ClientType;
  name: string;
  enabled: boolean;
  urlOverride: string;
  multiplier: number; // 10000=1倍
};

export const defaultClients: ClientConfig[] = [
  { id: 'claude', name: 'Claude', enabled: true, urlOverride: '', multiplier: 10000 },
  { id: 'openai', name: 'OpenAI', enabled: false, urlOverride: '', multiplier: 10000 },
  { id: 'codex', name: 'Codex', enabled: false, urlOverride: '', multiplier: 10000 },
  { id: 'gemini', name: 'Gemini', enabled: false, urlOverride: '', multiplier: 10000 },
];

// Form data types
export type ProviderFormData = {
  type:
    | 'custom'
    | 'antigravity'
    | 'bedrock'
    | 'kiro'
    | 'codex'
    | 'claude'
    | 'openrouter'
    | 'commandcode'
    | 'zai'
    | 'workbuddy-ai'
    | 'grok'
    | 'newapi'
    | 'ollama'
    | 'fal';
  name: string;
  selectedTemplate: string | null;
  baseURL: string;
  backend: CustomBackend;
  apiKey: string;
  clients: ClientConfig[];
  // Disguise: which client identity to present to the upstream relay.
  // Re-uses the canonical DisguiseType enum from the transport layer so the
  // form types stay in sync if the protocol enum is extended.
  disguiseType?: DisguiseType;
  cloakMode?: 'auto' | 'always' | 'never';
  cloakStrictMode?: boolean;
  cloakSensitiveWords?: string;
  modelMappings?: TemplateModelMapping[]; // 模型映射
  logo?: string; // Logo URL
  disableErrorCooldown?: boolean;
  smartMappingRetryEnabled?: boolean;
  smartMappingRetryLimit?: number;
  retryOpenAIPolicyFlaggedPrompt?: boolean;
  openAISystemPrompt?: string;
  reasoning?: ReasoningPolicy;
  maxConcurrency?: number;
  runtimeContextLimit?: number;
  runtimeContextLimits?: Record<string, number>;
  proxyURL?: string;
  excludeFromExport?: boolean;
  blackBox?: boolean;
  // undefined = 默认透传;false = 旧的硬编码 /responses。
  responsesPassthrough?: boolean;
  responsesWebSocket?: boolean;
};

// Create step type
export type CreateStep =
  | 'select-type'
  | 'custom-config'
  | 'antigravity-import'
  | 'kiro-import'
  | 'codex-import'
  | 'claude-import'
  | 'bedrock-config';
