export interface VaultMeta {
  address: string;
  label: string;
  kind: 'master' | 'member';
  sourceId?: string;
  derivationPath?: string;
}

export interface DerivedWallet {
  address: string;
  label: string;
  path: string;
}

export interface MnemonicSource {
  id: string;
  label: string;
  nextIndex: number;
  wallets: DerivedWallet[];
}

export interface Settings {
  chainId: number;
  arena: string;
  master: string;
  contract: string;
  masterPlays: boolean;
  rounds: number; // 10 | 12 | 0 (满体力)
  batchSize: number;
  dynamicExtraRounds: boolean;
  extraRoundsLimit: number;
  factionStrategy: 'balanced' | 'wen' | 'wu' | 'random' | 'fixed';
  fixedSect: number; // 1..24
  queueFactionFilter: 'all' | 'wen' | 'wu' | 'alternate';
  autoSweepAfterRun: boolean;
  initialFT: number;
  tokenPrice: number;
  theme: 'light' | 'dark';
  all: boolean;
  selected: string[];
}

export interface Overview {
  total: number;
  upgraded: number;
  currentGameId: number;
  waitingCount: number;
  oldestUnsettled: number;
  entryFee: string;
  sectPrizePool: string;
  stipendPool: string;
  masterBalance: string;
  masterGas: string;
}

export interface RewardSummary {
  arena: string;
  banner: string;
  sect: string;
  lineage: string;
  stipend: string;
  vesting: string;
  total: string;
}

export interface Pulse {
  who: string;
  label: string;
  stamina: number;
  matchesToday: number;
  activeBanners: number;
  totalBanners: number;
  todayNewBanners: number;
  winFlags: number;
  winFlagsToday: number;
  loseFlags: number;
  loseFlagsToday: number;
  lineageUnlockGames: number;
  lastGame: number;
  sect: number;
  faction: '文' | '武' | '未绑';
  mentor: string;
  delegated: boolean;
  inRoster: boolean;
  inQueue: boolean;
  hasJoined: boolean;
  approved: boolean;
  canHarvest: boolean;
  wallet: string;
  gasBalance: string;
  arenaClaimable: string;
  bannerClaimable: string;
  sectClaimable: string;
  lineageClaimable: string;
  stipendClaimable: string;
  vestingClaimable: string;
  timedClaimable: string;
  total: string;
  ready: string;
  netFT: string;
}

export interface BatchProgress {
  reason?: string;
  running: boolean;
  round: number;
  rounds: number;
  extraPlayed: number;
  completedAccts: number;
  totalAccts: number;
  activeAcct?: string;
  step: string;
  entered: number;
  skipped: number;
}

export interface LedgerEvent {
  at: string;
  day: string;
  kind: string;
  category?: string;
  accounts: number;
  amountFT: string;
  txHash?: string;
  note: string;
}

export interface DailyAccountRow {
  address: string;
  label: string;
  faction: string;
  sect: number;
  rounds: number;
  winFlags: number;
  loseFlags: number;
  stakeCostFT: number;
  matchEarnFT: number;
  lineageFT: number;
  bannerReleaseFT: number;
  stipendFT: number;
  sectPrizeFT: number;
  netProfitFT: number;
}

export interface LivePrice {
  seeded: boolean;
  priceInF: number;
  priceUSD: number;
  source: string;
}

export interface DailyLedger {
  day: string;
  dayIndex: number;
  remainingFT: number;
  baseRounds: number;
  extraRounds: number;
  totalRounds: number;
  winFlagsToday: number;
  loseFlagsToday: number;
  totalWinFlags: number;
  totalLoseFlags: number;
  activeBanners: number;
  stakeCostFT: number;
  matchEarnFT: number;
  matchEarnSource: string;
  bannerReleaseFT: number;
  bannerSource: string;
  selfLineageFT: number;
  discipleAwardFT: number;
  stipendFT: number;
  sectPrizeFT: number;
  totalIncomeFT: number;
  netProfitFT: number;
  pendingAccrual: number;
  cumNetCostFT: number;
  priceUSD: number;
  priceInF: number;
  priceSource: string;
  claimedFT: number;
  netDeltaFT: string;
  accounts?: DailyAccountRow[];
}

export interface AccountLedger {
  address: string;
  netFT: string;
  claimedFT: string;
}

export interface LedgerSummary {
  todayDay: string;
  recordedDays: number;
  totalRoundsAll: number;
  totalFlagsAll: number;
  totalWinFlags: number;
  totalLoseFlags: number;
  totalStakeCostFT: string;
  totalIncomeFT: string;
  cumNetCostFT: string;
  todayNetFT: string;
  todayStakeCostFT: string;
  todayIncomeFT: string;
  todayClaimedFT: string;
  todayBase: number;
  todayExtra: number;
  totalClaimedFT: string;
  totalNetFT: string;
  days: DailyLedger[];
  accounts: AccountLedger[];
  events: LedgerEvent[];
}

export interface LogLine {
  at: string;
  kind: '' | 'ok' | 'warn' | 'bad';
  text: string;
}

export interface ViewState {
  systemName: string;
  dataDir: string;
  vaultPath: string;
  balancesUpdated?: string;
  balanceError?: string;
  pending?: { hash: string; kind: string; at: string };
  pendingError?: string;
  mnemonicSources: MnemonicSource[];
  importCommands: Record<string, string>;
  settings: Settings;
  locked: boolean;
  lockIn: number;
  hasVault: boolean;
  masterReady: boolean;
  delegations?: Record<string, boolean>;
  delegationError?: string;
  busy: string;
  contract: string;
  net: string;
  block: number;
  seats: VaultMeta[];
  master: string;
  overview?: Overview;
  rewards: RewardSummary;
  rows: Pulse[];
  batch: BatchProgress;
  ledger: LedgerSummary;
  livePrice?: LivePrice;
  log: LogLine[];
  gasPrice: string;
  windowResetIn: number;
}
