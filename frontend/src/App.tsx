import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Activity,
  Award,
  BookOpen,
  Coins,
  Flame,
  Fuel,
  KeyRound,
  Lock,
  Moon,
  Play,
  RefreshCw,
  Settings as SettingsIcon,
  ShieldCheck,
  Square,
  Sun,
  Users,
  Zap,
} from 'lucide-react';
import { apiGet, apiPost, formatCountdown, initToken, shortAddr } from './api';
import type { Pulse, ViewState } from './types';

type TabKey = 'run' | 'ledger' | 'settings';

const REWARD_ITEMS = [
  { key: 'arena', cat: 1, title: '擂台 · FT', btn: '领取擂台' },
  { key: 'banner', cat: 2, title: '帅旗日赏 · FT', btn: '领取帅旗日赏' },
  { key: 'lineage', cat: 4, title: '师承 · FT', btn: '领取师承' },
  { key: 'sect', cat: 3, title: '宗门大奖 · FT', btn: '领取宗门大奖' },
  { key: 'stipend', cat: 5, title: '御赐封赏 · FT', btn: '领取御赐封赏' },
  { key: 'vesting', cat: 6, title: '共建 · FT', btn: '领取共建' },
] as const;

export default function App() {
  const [view, setView] = useState<ViewState | null>(null);
  const [tab, setTab] = useState<TabKey>('run');
  const [error, setError] = useState<string>('');
  const [password, setPassword] = useState('');
  const [shifuInput, setShifuInput] = useState('');
  const [contractInput, setContractInput] = useState('');
  const [fundAmount, setFundAmount] = useState('180');
  const [deriveSource, setDeriveSource] = useState('');
  const [deriveFrom, setDeriveFrom] = useState(1);
  const [deriveCount, setDeriveCount] = useState(6);
  const [derivePrefix, setDerivePrefix] = useState('#');
  const [derivePassword, setDerivePassword] = useState('');
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [selectedInit, setSelectedInit] = useState(false);
  const [setupSelected, setSetupSelected] = useState<Set<string>>(new Set());
  const [setupInit, setSetupInit] = useState(false);
  const [expandedDay, setExpandedDay] = useState<string | null>(null);
  const [syncMode, setSyncMode] = useState<'all' | 'today' | '7d' | 'range'>('all');
  const [syncFrom, setSyncFrom] = useState('2026-12-19');
  const [syncTo, setSyncTo] = useState('2026-12-20');
  const [initialFTInput, setInitialFTInput] = useState<string>('');
  const [tokenPriceInput, setTokenPriceInput] = useState<string>('');
  const [valuationInit, setValuationInit] = useState(false);

  const theme = view?.settings?.theme || 'light';

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
  }, [theme]);

  const fetchState = useCallback(async () => {
    try {
      const s = await apiGet('/api/state');
      setView(s);
      setError('');
      if (!selectedInit && s.rows && s.rows.length > 0) {
        const rosterAddrs = s.rows.filter((r) => r.inRoster).map((r) => r.who);
        if (s.settings.selected && s.settings.selected.length > 0) {
          const valid = s.settings.selected.filter((a) => rosterAddrs.includes(a));
          setSelected(new Set(valid.length > 0 ? valid : rosterAddrs));
        } else {
          setSelected(new Set(rosterAddrs));
        }
        setSelectedInit(true);
      }
      if (!setupInit && s.seats && s.seats.length > 0) {
        setSetupSelected(new Set(s.seats.map((x) => x.address)));
        setSetupInit(true);
      }
      if (!valuationInit && s.settings) {
        setInitialFTInput(s.settings.initialFT ? String(s.settings.initialFT) : '0');
        setTokenPriceInput(s.settings.tokenPrice ? String(s.settings.tokenPrice) : '0');
        setValuationInit(true);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, [selectedInit]);

  useEffect(() => {
    initToken();
    fetchState();
    const timer = window.setInterval(fetchState, 4000);
    return () => window.clearInterval(timer);
  }, [fetchState]);

  const act = async (path: string, body: Record<string, unknown> = {}) => {
    setError('');
    try {
      const s = await apiPost(path, body);
      setView(s);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  };

  const updateSettings = (patch: Record<string, unknown>) => act('/api/settings', patch);

  const toggleTheme = () => {
    const next = theme === 'light' ? 'dark' : 'light';
    updateSettings({ theme: next });
  };

  const rows: Pulse[] = view?.rows || [];
  const seats = view?.seats || [];
  const masterAddr = view?.master || '';
  const busy = Boolean(view?.busy);
  const running = Boolean(view?.batch?.running);

  const selectedList = useMemo(() => Array.from(selected), [selected]);
  const setupSelectedList = useMemo(() => Array.from(setupSelected), [setupSelected]);

  const toggleAddr = (addr: string) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(addr)) next.delete(addr);
      else next.add(addr);
      return next;
    });
  };

  const toggleSetupAddr = (addr: string) => {
    setSetupSelected((prev) => {
      const next = new Set(prev);
      if (next.has(addr)) next.delete(addr);
      else next.add(addr);
      return next;
    });
  };

  const rosterRows = useMemo(() => rows.filter((r) => r.inRoster), [rows]);

  const selectAll = () => setSelected(new Set(rosterRows.map((r) => r.who)));
  const selectSubsOnly = () =>
    setSelected(new Set(rosterRows.filter((r) => r.who.toLowerCase() !== masterAddr.toLowerCase()).map((r) => r.who)));
  const clearSelection = () => setSelected(new Set());

  const selectGroup = (setter: React.Dispatch<React.SetStateAction<Set<string>>>, addrs: string[]) => {
    setter((prev) => {
      const next = new Set(prev);
      addrs.forEach((a) => next.add(a));
      return next;
    });
  };

  const deselectGroup = (setter: React.Dispatch<React.SetStateAction<Set<string>>>, addrs: string[]) => {
    setter((prev) => {
      const next = new Set(prev);
      addrs.forEach((a) => next.delete(a));
      return next;
    });
  };

  // Run-page rows: ONLY accounts already added to on-chain roster
  const groupedRows = useMemo(() => {
    const masterRow = rosterRows.find((r) => r.who.toLowerCase() === masterAddr.toLowerCase());
    const subs = rosterRows.filter((r) => r.who.toLowerCase() !== masterAddr.toLowerCase());
    const groups: { idx: number; items: Pulse[] }[] = [];
    for (let i = 0; i < subs.length; i += 24) {
      groups.push({ idx: Math.floor(i / 24) + 1, items: subs.slice(i, i + 24) });
    }
    return { masterRow, groups };
  }, [rosterRows, masterAddr]);

  // Settings-page accounts: ALL local imported/derived seats merged with live pulse status
  const setupGroups = useMemo(() => {
    const pulseByAddr = new Map(rows.map((r) => [r.who.toLowerCase(), r]));
    const delegs = view?.delegations || {};
    const merged = seats.map((seat) => {
      const p = pulseByAddr.get(seat.address.toLowerCase());
      return {
        seat,
        delegated: p ? p.delegated : Boolean(delegs[seat.address]),
        inRoster: p ? p.inRoster : false,
        sect: p ? p.sect : 0,
        faction: p ? p.faction : ('未绑' as const),
        approved: p ? p.approved : false,
        wallet: p ? p.wallet : '—',
        gasBalance: p ? p.gasBalance : '—',
      };
    });
    const masterItem = merged.find((x) => x.seat.address.toLowerCase() === masterAddr.toLowerCase());
    const subs = merged.filter((x) => x.seat.address.toLowerCase() !== masterAddr.toLowerCase());
    const groups: { idx: number; items: typeof subs }[] = [];
    for (let i = 0; i < subs.length; i += 24) {
      groups.push({ idx: Math.floor(i / 24) + 1, items: subs.slice(i, i + 24) });
    }
    return { masterItem, groups, total: merged.length };
  }, [seats, rows, view?.delegations, masterAddr]);

  // Compute KPI metrics
  const kpi = useMemo(() => {
    let completed = 0;
    let baseRounds = 0;
    let extraRounds = 0;
    for (const r of rows) {
      if (r.stamina === 0 || r.matchesToday >= 12) completed++;
      if (r.matchesToday > 12) {
        baseRounds += 12;
        extraRounds += r.matchesToday - 12;
      } else {
        baseRounds += r.matchesToday;
      }
    }
    return {
      completed,
      total: rows.length || seats.length,
      baseRounds,
      baseTarget: (rows.length || seats.length) * 12,
      extraRounds,
      availFT: view?.overview?.masterBalance || '0',
      todayNet: view?.ledger?.todayNetFT || '0',
    };
  }, [rows, seats.length, view?.overview?.masterBalance, view?.ledger?.todayNetFT]);

  const startBatchRun = () => {
    if (!view) return;
    act('/api/batch/start', {
      rounds: view.settings.rounds,
      batchSize: view.settings.batchSize || 6,
      dynamicExtraRounds: view.settings.dynamicExtraRounds,
      extraRoundsLimit: view.settings.extraRoundsLimit,
      queueFactionFilter: view.settings.queueFactionFilter,
      autoSweepAfterRun: view.settings.autoSweepAfterRun,
      who: selectedList,
    });
  };

  if (!view) {
    return (
      <div className="light-shell">
        <div className="card">
          <div className="card-title">正在连接本地凌烟阁决终端…</div>
          {error && <div className="alert alert-error" style={{ marginTop: 12 }}>{error}</div>}
        </div>
      </div>
    );
  }

  // ---- Render Main Content Panels ----
  const renderRunPanel = () => (
    <>
      {theme === 'dark' && (
        <div className="dark-hero">
          <svg className="dark-hero-bg" viewBox="0 0 1000 180" preserveAspectRatio="none">
            <defs>
              <radialGradient id="moon" cx="72%" cy="32%" r="22%">
                <stop offset="0%" stopColor="#ffe7b3" stopOpacity="0.85" />
                <stop offset="100%" stopColor="#ffe7b3" stopOpacity="0" />
              </radialGradient>
            </defs>
            <rect width="1000" height="180" fill="url(#moon)" />
            <path
              d="M520 180 L520 120 L560 96 L620 96 L660 120 L660 180 M680 180 L680 105 L740 72 L810 72 L870 105 L870 180 M885 180 L885 126 L925 104 L975 104 L1000 126 L1000 180"
              fill="#d9a441"
              fillOpacity="0.22"
            />
          </svg>
          <div className="dark-hero-content">
            <div>
              <div className="dark-hero-kicker">
                {view.settings.dynamicExtraRounds ? '动态加局 · 逐号周转' : '标准周转 · 满额即停'} · Anubis 6714 · 区块 #{view.block || '—'}
              </div>
              <div className="dark-hero-title">
                今日运行
                <span className={`badge ${running ? 'badge-ok' : 'badge-warn'}`}>
                  {running ? '● 运行中' : view.busy ? `● ${view.busy}` : '● 待机'}
                </span>
              </div>
              <div className="card-sub">
                {running
                  ? `${view.batch.step} · 已完成 ${view.batch.completedAccts}/${view.batch.totalAccts} 号`
                  : `当前对局 #${view.overview?.currentGameId ?? '—'} · 排队 ${view.overview?.waitingCount ?? 0}/24 · 每局 ${view.overview?.entryFee ?? '90'} FT`}
              </div>
            </div>
            <div className="flex-row">
              {!running ? (
                <button className="btn btn-primary" disabled={busy || view.locked || selectedList.length === 0} onClick={startBatchRun}>
                  <Play size={15} /> 开跑 ({selectedList.length} 号)
                </button>
              ) : (
                <button className="btn btn-danger" onClick={() => act('/api/batch/stop')}>
                  <Square size={15} /> 停止并收尾
                </button>
              )}
              <button className="btn" disabled={busy || view.locked} onClick={() => act('/api/claim', { who: selectedList, category: 0, sweep: true })}>
                <Coins size={15} /> 一键领取并归集
              </button>
              <button className="btn" disabled={busy || view.locked} onClick={() => act('/api/sweepgas', { who: selectedList })}>
                <Fuel size={15} /> 收集 Gas
              </button>
            </div>
          </div>
        </div>
      )}

      {/* KPI Cards (shown in Dark theme prominently, compact in Light) */}
      {theme === 'dark' && (
        <div className="kpi-grid">
          <div className="kpi-card">
            <div className="kpi-label">已完成账号</div>
            <div className="kpi-value">{kpi.completed} / {kpi.total} 个</div>
          </div>
          <div className="kpi-card">
            <div className="kpi-label">基础局数</div>
            <div className="kpi-value">{kpi.baseRounds} / {kpi.baseTarget}</div>
          </div>
          <div className="kpi-card">
            <div className="kpi-label">额外加局</div>
            <div className="kpi-value gold">{kpi.extraRounds} 局</div>
          </div>
          <div className="kpi-card">
            <div className="kpi-label">主号可用 · FT</div>
            <div className="kpi-value">{kpi.availFT}</div>
          </div>
          <div className="kpi-card">
            <div className="kpi-label">今日净增 · FT</div>
            <div className={`kpi-value ${kpi.todayNet.startsWith('-') ? 'neg' : 'pos'}`}>
              {kpi.todayNet}
            </div>
          </div>
        </div>
      )}

      {/* Control Strip (Light primary action bar & strategy controls for both themes) */}
      <div className="card">
        <div className="card-header">
          <div>
            <div className="card-title">
              <Flame size={16} /> 天天中帅旗 · 对局与策略控制
            </div>
            <div className="card-sub">
              每批 {view.settings.batchSize || 6} 号 · 每局 90 FT（优先抵扣擂台奖励）· 每日 08:00 换日重置 12 体力 + 帅旗加体
            </div>
          </div>
          <div className="flex-row">
            {theme === 'light' && (
              <>
                {!running ? (
                  <button className="btn btn-primary" disabled={busy || view.locked || selectedList.length === 0} onClick={startBatchRun}>
                    <Play size={14} /> 开跑
                  </button>
                ) : (
                  <button className="btn btn-danger" onClick={() => act('/api/batch/stop')}>
                    <Square size={14} /> 停止并暂停
                  </button>
                )}
                <button className="btn" disabled={busy || view.locked} onClick={() => act('/api/claim', { who: selectedList, category: 0, sweep: true })}>
                  一键领取并归集
                </button>
                <button className="btn" disabled={busy || view.locked} onClick={() => act('/api/sweepgas', { who: selectedList })}>
                  一键收集 Gas 到主号
                </button>
              </>
            )}
            <button className="btn" disabled={busy || view.locked} onClick={() => act('/api/receipts')}>
              查回执与结算
            </button>
            <button className="btn" disabled={busy || view.locked} onClick={() => act('/api/refresh')}>
              <RefreshCw size={14} /> 刷新
            </button>
          </div>
        </div>

        <div className="flex-row" style={{ gap: 16 }}>
          <div className="flex-row">
            <span className="card-sub">每号本次场数</span>
            <div className="seg-group">
              {[
                { label: '10', val: 10 },
                { label: '12', val: 12 },
                { label: '满', val: 0 },
              ].map((opt) => (
                <button
                  key={opt.val}
                  className={`seg-btn ${view.settings.rounds === opt.val ? 'active' : ''}`}
                  onClick={() => updateSettings({ rounds: opt.val })}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          </div>

          <label className="flex-row" style={{ cursor: 'pointer', gap: 6 }}>
            <input
              type="checkbox"
              checked={view.settings.dynamicExtraRounds}
              onChange={(e) => updateSettings({ dynamicExtraRounds: e.target.checked })}
            />
            <span>动态加局（帅旗余体自动补局）</span>
          </label>

          {view.settings.dynamicExtraRounds && (
            <div className="flex-row" style={{ gap: 6 }}>
              <span className="card-sub">加局上限(0=打满)</span>
              <input
                className="input mono"
                type="number"
                min={0}
                max={48}
                style={{ width: 68 }}
                value={view.settings.extraRoundsLimit}
                onChange={(e) => updateSettings({ extraRoundsLimit: Number(e.target.value) || 0 })}
              />
            </div>
          )}

          <div className="flex-row" style={{ gap: 6 }}>
            <span className="card-sub">阵营调度</span>
            <select
              className="select"
              value={view.settings.queueFactionFilter}
              onChange={(e) => updateSettings({ queueFactionFilter: e.target.value })}
            >
              <option value="all">全部阵营</option>
              <option value="alternate">文武交替</option>
              <option value="wen">仅文阵 (01–12)</option>
              <option value="wu">仅武阵 (13–24)</option>
            </select>
          </div>

          <label className="flex-row" style={{ cursor: 'pointer', gap: 6 }}>
            <input
              type="checkbox"
              checked={view.settings.autoSweepAfterRun}
              onChange={(e) => updateSettings({ autoSweepAfterRun: e.target.checked })}
            />
            <span>跑完自动归集 FT</span>
          </label>
        </div>
      </div>

      {/* 赏功阁 · 当前可领 (6 Categories) */}
      <div className="card">
        <div className="card-header">
          <div className="card-title">
            <Award size={16} /> 赏功阁 · 当前可领
          </div>
          <div className="card-sub">
            师承与封赏窗口剩余 <strong className="mono">{formatCountdown(view.windowResetIn)}</strong>（08:00 换日）
          </div>
        </div>
        <div className="reward-grid">
          {REWARD_ITEMS.map((item) => (
            <div key={item.key} className="reward-card">
              <div>
                <div className="reward-name">{item.title}</div>
                <div className="reward-val mono">{view.rewards?.[item.key] ?? '0'}</div>
              </div>
              <button
                className="btn btn-sm"
                disabled={busy || view.locked || selectedList.length === 0}
                onClick={() => act('/api/claim', { who: selectedList, category: item.cat, sweep: false })}
              >
                {item.btn}
              </button>
            </div>
          ))}
        </div>
        <div className="card-sub" style={{ marginTop: 10 }}>
          一键归集包含共建与本金，将所选子号全部 FT 转回主号并清零余额（每批 {view.settings.batchSize || 6} 号自动分批）。单项领取留在原钱包。
        </div>
      </div>

      {/* 账号名册 / 参赛队列 */}
      <div className="card">
        <div className="card-header">
          <div>
            <div className="card-title">
              <Users size={16} /> 参赛名册（仅显示已入链上名册账号）· 已选 {selectedList.length}/{rosterRows.length}
            </div>
            <div className="card-sub">
              新派生的子号请先在「设置」页面勾选并完成 1.委托 → 2.写入链上名册 → 3.拜师授权，入册后才会出现在此处
            </div>
          </div>
          <div className="flex-row">
            <button className="btn btn-sm" onClick={selectAll}>全选</button>
            <button className="btn btn-sm" onClick={selectSubsOnly}>仅子号</button>
            <button className="btn btn-sm" onClick={clearSelection}>全不选</button>
          </div>
        </div>

        <div className="table-wrap">
          <table className="roster">
            <thead>
              <tr>
                <th>选择</th>
                <th>账号 · 委托</th>
                <th>阵营 / 宗门</th>
                <th>余额 FT</th>
                <th>gasDAI</th>
                <th>今日局数</th>
                <th>剩余体力</th>
                <th>胜旗 180 FT</th>
                <th>负旗 90 FT</th>
                <th>师承解锁</th>
                <th>限时可领</th>
                <th>宗门大奖</th>
                <th>累计净赚 FT</th>
                <th>师傅</th>
              </tr>
            </thead>
            <tbody>
              {rosterRows.length === 0 && (
                <tr>
                  <td colSpan={14} style={{ textAlign: 'center', padding: 24, color: 'var(--text-muted)' }}>
                    {view.locked
                      ? '请先前往「设置」解锁本地密钥文件'
                      : !view.contract
                      ? '请先在「设置」中部署或连接 FuntangSquad 合约'
                      : '暂无已入链上名册的账号 —— 请到「设置」页勾选要打的账号并执行「1.委托 → 2.写入链上名册 → 3.拜师授权」'}
                  </td>
                </tr>
              )}

              {groupedRows.masterRow && renderAccountRow(groupedRows.masterRow, true)}

              {groupedRows.groups.map((grp) => (
                <React.Fragment key={grp.idx}>
                  <tr className="group-row">
                    <td colSpan={14}>
                      <div className="flex-row" style={{ justifyContent: 'space-between' }}>
                        <span>
                          第 {grp.idx} 组 · {grp.items.length} 号（#{(grp.idx - 1) * 24 + 1} – #{(grp.idx - 1) * 24 + grp.items.length}）
                        </span>
                        <div className="flex-row">
                          <button
                            className="btn btn-sm"
                            onClick={() => selectGroup(setSelected, grp.items.map((x) => x.who))}
                          >
                            选择本组
                          </button>
                          <button
                            className="btn btn-sm"
                            onClick={() => deselectGroup(setSelected, grp.items.map((x) => x.who))}
                          >
                            取消本组
                          </button>
                        </div>
                      </div>
                    </td>
                  </tr>
                  {grp.items.map((r) => renderAccountRow(r, false))}
                </React.Fragment>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {/* Operation Logs */}
      <div className="card">
        <div className="card-header">
          <div className="card-title"><Activity size={16} /> 运行日志</div>
          <div className="card-sub">上次刷新：{view.balancesUpdated || '—'}</div>
        </div>
        <div className="log-box">
          {(view.log || []).length === 0 ? (
            <div className="card-sub">暂无日志记录</div>
          ) : (
            view.log.map((l, idx) => (
              <div key={idx} className={`log-line ${l.kind}`}>
                <span>{l.at}</span>
                <span>{l.text}</span>
              </div>
            ))
          )}
        </div>
      </div>
    </>
  );

  const renderAccountRow = (r: Pulse, isMaster: boolean) => {
    const checked = selected.has(r.who);
    const factionCls = r.faction === '文' ? 'wen' : r.faction === '武' ? 'wu' : 'none';
    const netPos = r.netFT.startsWith('+');
    const netNeg = r.netFT.startsWith('-');
    return (
      <tr key={r.who}>
        <td>
          <input type="checkbox" checked={checked} onChange={() => toggleAddr(r.who)} />
        </td>
        <td>
          <div className="flex-row" style={{ gap: 6 }}>
            <strong>{r.label || (isMaster ? '主号' : shortAddr(r.who))}</strong>
            <span className="mono card-sub">{shortAddr(r.who)}</span>
            <span className={`badge ${r.delegated ? 'badge-ok' : 'badge-muted'}`}>
              {r.delegated ? '已委托' : '未委托'}
            </span>
            {r.inQueue && <span className="badge badge-warn">排队中</span>}
          </div>
        </td>
        <td>
          <span className={`faction-dot ${factionCls}`}>{r.faction === '未绑' ? '—' : r.faction}</span>
          {r.sect > 0 ? `已绑 ${r.sect}` : '未绑宗门'}
        </td>
        <td className="mono">{r.wallet}</td>
        <td className="mono card-sub">{r.gasBalance}</td>
        <td className="mono">
          <strong>{r.matchesToday}</strong>/12
          {r.matchesToday > 12 && <span className="badge badge-warn" style={{ marginLeft: 4 }}>+{r.matchesToday - 12}</span>}
        </td>
        <td className="mono">
          <Zap size={12} style={{ verticalAlign: 'middle', color: 'var(--gold)' }} /> {r.stamina}
        </td>
        <td className="mono">
          <strong>{r.winFlags ?? 0}</strong>{' '}
          <span className={`badge ${(r.winFlagsToday ?? 0) > 0 ? 'badge-ok' : 'badge-muted'}`}>
            +{r.winFlagsToday ?? 0}
          </span>
        </td>
        <td className="mono">
          <strong>{r.loseFlags ?? 0}</strong>{' '}
          <span className={`badge ${(r.loseFlagsToday ?? 0) > 0 ? 'badge-ok' : 'badge-muted'}`}>
            +{r.loseFlagsToday ?? 0}
          </span>
        </td>
        <td className="mono">{r.lineageUnlockGames}/10</td>
        <td className="mono">
          {r.timedClaimable && r.timedClaimable !== '0' ? (
            <span className="badge badge-warn">{r.timedClaimable} FT</span>
          ) : (
            <span className="card-sub">0</span>
          )}
        </td>
        <td className="mono">
          {r.sectClaimable !== '0' ? (
            <span className="badge badge-warn">已中 {r.sectClaimable} FT</span>
          ) : (
            <span className="card-sub">未中</span>
          )}
        </td>
        <td className="mono" style={{ color: netPos ? 'var(--ok)' : netNeg ? 'var(--danger)' : 'var(--text-muted)' }}>
          {r.netFT}
        </td>
        <td className="mono card-sub">{r.mentor ? shortAddr(r.mentor) : '—'}</td>
      </tr>
    );
  };

  const renderLedgerPanel = () => {
    const initFT = Math.max(0, parseFloat(initialFTInput) || view.settings.initialFT || 0);
    const liveUSD = view.livePrice?.priceUSD || 0;
    const price = liveUSD > 0 ? liveUSD : Math.max(0, parseFloat(tokenPriceInput) || view.settings.tokenPrice || 0);
    const cumNetNum = parseFloat(view.ledger?.totalNetFT || '0') || 0;
    const latestOnChainRemFT = view.ledger?.days?.[0]?.remainingFT || 0;

    // Rolling daily remaining FT:
    // Day 1 remaining = initFT + Day 1 cash netProfit (which reconciles to exact on-chain balance!)
    // Day k remaining = Day (k-1) remaining + Day k cash netProfit
    const ascDays = [...(view.ledger?.days || [])].sort((a, b) => a.day.localeCompare(b.day));
    const rollingRemByDay = new Map<string, number>();
    let runningRem = initFT;
    for (const d of ascDays) {
      runningRem = runningRem + d.netProfitFT;
      rollingRemByDay.set(d.day, runningRem);
    }

    const theoryRemFT = initFT > 0 ? runningRem : latestOnChainRemFT;
    const totalValueUSD = theoryRemFT * price;
    const initialValueUSD = initFT * price;
    const netValueUSD = cumNetNum * price;

    return (
    <>
      {/* 初始币量与实时币价估值条 */}
      <div className="card">
        <div className="card-header" style={{ marginBottom: 10 }}>
          <div className="card-title">
            <Coins size={16} /> 本金与实时币价估值
            <span className={`badge ${view.livePrice?.seeded ? 'badge-ok' : 'badge-warn'}`}>
              {view.livePrice?.seeded
                ? `已开市 · ${view.livePrice.source}${view.livePrice.priceUSD > 0 ? ` $${view.livePrice.priceUSD.toFixed(4)}` : view.livePrice.priceInF > 0 ? ` ${view.livePrice.priceInF.toFixed(4)} fLGNS` : ''}`
                : 'FT 主池待开市（开市后自动拉取每日实时币价）'}
            </span>
          </div>
          <div className="card-sub">
            保存初始币量后，自动以链上真实余额精确校准当日落袋盈亏（初始币量 + 当日盈亏 = 链上剩余币量，一分不差）
          </div>
        </div>
        <div className="flex-row" style={{ gap: 14 }}>
          <label className="flex-row" style={{ gap: 6 }}>
            <span className="card-sub">初始币量 (FT)</span>
            <input
              className="input mono"
              type="number"
              min={0}
              step="any"
              style={{ width: 115 }}
              value={initialFTInput}
              onChange={(e) => setInitialFTInput(e.target.value)}
              placeholder="例如 2200"
            />
          </label>
          <label className="flex-row" style={{ gap: 6 }}>
            <span className="card-sub">兜底币价 (U)</span>
            <input
              className="input mono"
              type="number"
              min={0}
              step="any"
              style={{ width: 105 }}
              value={tokenPriceInput}
              onChange={(e) => setTokenPriceInput(e.target.value)}
              placeholder="待开市可手填"
            />
          </label>
          <button
            className="btn btn-primary btn-sm"
            disabled={busy}
            onClick={async () => {
              await updateSettings({
                initialFT: Math.max(0, parseFloat(initialFTInput) || 0),
                tokenPrice: Math.max(0, parseFloat(tokenPriceInput) || 0),
              });
              if (view.contract && !view.locked) {
                await act('/api/ledger/sync', { mode: 'all' });
              }
            }}
          >
            保存并校准账簿
          </button>

          <div className="flex-row" style={{ marginLeft: 'auto', gap: 18 }}>
            <div>
              <div className="card-sub">剩余币量 FT（账面 / 链上）</div>
              <div className="mono" style={{ fontWeight: 700, fontSize: 15 }}>
                {theoryRemFT.toFixed(2)}{' '}
                <span className="card-sub" style={{ fontWeight: 400 }}>
                  / {latestOnChainRemFT.toFixed(2)}
                </span>
              </div>
            </div>
            <div>
              <div className="card-sub">当前总价值 (U)</div>
              <div className="mono" style={{ fontWeight: 700, fontSize: 16, color: 'var(--gold)' }}>
                {price > 0 ? `$${totalValueUSD.toFixed(2)}` : '待开市'}
              </div>
            </div>
            {initFT > 0 && price > 0 && (
              <div>
                <div className="card-sub">初始本金价值 (U)</div>
                <div className="mono" style={{ fontWeight: 600, fontSize: 14 }}>
                  ${initialValueUSD.toFixed(2)}
                </div>
              </div>
            )}
          </div>
        </div>
      </div>

      <div className="kpi-grid">
        <div className="kpi-card">
          <div className="kpi-label">已录天数 / 累计场次</div>
          <div className="kpi-value mono">
            {view.ledger?.recordedDays || 0} 天 · {view.ledger?.totalRoundsAll || 0} 局
          </div>
        </div>
        <div className="kpi-card">
          <div className="kpi-label">累计中帅旗（胜 / 负）</div>
          <div className="kpi-value mono gold">
            {view.ledger?.totalFlagsAll || 0}{' '}
            <span style={{ fontSize: 13, fontWeight: 500, color: 'var(--text-muted)' }}>
              ({view.ledger?.totalWinFlags || 0} 胜 / {view.ledger?.totalLoseFlags || 0} 负)
            </span>
          </div>
        </div>
        <div className="kpi-card">
          <div className="kpi-label">累计质押投入消耗 · FT</div>
          <div className="kpi-value mono neg">{view.ledger?.totalStakeCostFT || '0.00'}</div>
          {price > 0 && (
            <div className="card-sub mono">
              ≈ ${((parseFloat(view.ledger?.totalStakeCostFT || '0') || 0) * price).toFixed(2)} U
            </div>
          )}
        </div>
        <div className="kpi-card">
          <div className="kpi-label">累计净收益（收益−消耗）</div>
          <div className={`kpi-value mono ${(view.ledger?.totalNetFT || '').startsWith('-') ? 'neg' : 'pos'}`}>
            {view.ledger?.totalNetFT || '0.00'}
          </div>
          {price > 0 && (
            <div className="card-sub mono">
              ≈ {netValueUSD >= 0 ? `+$${netValueUSD.toFixed(2)}` : `-$${Math.abs(netValueUSD).toFixed(2)}`} U
            </div>
          )}
        </div>
        <div className="kpi-card">
          <div className="kpi-label">累计净投入（消耗−收益）</div>
          <div className={`kpi-value mono ${(view.ledger?.cumNetCostFT || '').startsWith('-') ? 'pos' : 'neg'}`}>
            {view.ledger?.cumNetCostFT || '0.00'}
          </div>
          {price > 0 && (
            <div className="card-sub mono">
              ≈ ${((parseFloat(view.ledger?.cumNetCostFT || '0') || 0) * price).toFixed(2)} U
            </div>
          )}
        </div>
      </div>

      <div className="card">
        <div className="card-header">
          <div>
            <div className="card-title"><BookOpen size={16} /> 每日收益与投入明细账簿（点击任意日期展开本合约下逐号明细）</div>
            <div className="card-sub">
              自动从链上回溯近 14 天及所有历史中旗日数据；质押投入消耗 = 中旗数 × 90 FT；当日盈亏 = 各项收益 − 质押投入消耗
            </div>
          </div>
          <div className="flex-row">
            <select
              className="select"
              value={syncMode}
              onChange={(e) => setSyncMode(e.target.value as 'all' | 'today' | '7d' | 'range')}
            >
              <option value="all">全部历史（开服至今）</option>
              <option value="today">只更新今天</option>
              <option value="7d">最近 7 天</option>
              <option value="range">自定义日期区间</option>
            </select>
            {syncMode === 'range' && (
              <>
                <input
                  className="input mono"
                  type="date"
                  value={syncFrom}
                  onChange={(e) => setSyncFrom(e.target.value)}
                />
                <span className="card-sub">至</span>
                <input
                  className="input mono"
                  type="date"
                  value={syncTo}
                  onChange={(e) => setSyncTo(e.target.value)}
                />
              </>
            )}
            <button
              className="btn btn-primary btn-sm"
              disabled={busy || view.locked || !view.contract}
              onClick={() =>
                act('/api/ledger/sync', {
                  mode: syncMode,
                  fromDate: syncFrom,
                  toDate: syncTo,
                })
              }
            >
              <RefreshCw size={13} /> 拉取链上数据
            </button>
            <button className="btn btn-sm" disabled={view.locked} onClick={() => act('/api/ledger/reset')}>
              重置统计基准
            </button>
          </div>
        </div>
        <div className="table-wrap">
          <table className="roster">
            <thead>
              <tr>
                <th>日期（点击展开）</th>
                <th>第几天</th>
                <th>当日盈亏 (FT)</th>
                <th>每日剩余币量 (FT)</th>
                <th>总价值 (U)</th>
                <th>场次</th>
                <th>当日中旗(胜/负)</th>
                <th>累计帅旗</th>
                <th>质押投入消耗</th>
                <th>助阵&amp;主帅赚币</th>
                <th>师承奖</th>
                <th>徒弟奖</th>
                <th>帅旗日赏</th>
                <th>封赏/宗门奖</th>
                <th>累计净消耗</th>
              </tr>
            </thead>
            <tbody>
              {(view.ledger?.days || []).length === 0 ? (
                <tr><td colSpan={15} style={{ textAlign: 'center', padding: 18 }}>暂无历史日账簿</td></tr>
              ) : (
                view.ledger.days.map((d) => {
                  const isNeg = d.netProfitFT < -0.0001;
                  const isPos = d.netProfitFT > 0.0001;
                  const isOpen = expandedDay === d.day;
                  const dayRem = initFT > 0 ? (rollingRemByDay.get(d.day) ?? 0) : d.remainingFT;
                  return (
                    <React.Fragment key={d.day}>
                      <tr
                        onClick={() => setExpandedDay(isOpen ? null : d.day)}
                        style={{ cursor: 'pointer', background: isOpen ? 'var(--surface-2)' : undefined }}
                      >
                        <td className="mono" style={{ fontWeight: 600 }}>
                          {isOpen ? '▾ ' : '▸ '}
                          {d.day}
                        </td>
                        <td className="mono card-sub">{d.dayIndex}</td>
                        <td
                          className="mono"
                          style={{
                            fontWeight: 700,
                            color: isNeg ? 'var(--danger)' : isPos ? 'var(--ok)' : 'var(--text-muted)',
                            background: isNeg ? 'var(--danger-soft)' : isPos ? 'var(--ok-soft)' : 'transparent',
                          }}
                        >
                          {d.netDeltaFT}
                        </td>
                        <td className="mono" style={{ fontWeight: 600 }}>
                          {dayRem > 0 || initFT > 0 ? dayRem.toFixed(2) : '—'}
                          {initFT > 0 && d.remainingFT > 0 && (
                            <div style={{ fontSize: 10, color: 'var(--text-muted)' }}>链上 {d.remainingFT.toFixed(2)}</div>
                          )}
                        </td>
                        <td className="mono" style={{ color: 'var(--gold)', fontWeight: 600 }}>
                          {(() => {
                            const dp = d.priceUSD > 0 ? d.priceUSD : price;
                            return dp > 0 && (dayRem > 0 || initFT > 0) ? (
                              <>
                                ${(dayRem * dp).toFixed(2)}
                                <div style={{ fontSize: 10, color: 'var(--text-muted)' }}>@${dp.toFixed(4)}</div>
                              </>
                            ) : (
                              <span className="card-sub">{d.priceSource || '待开市'}</span>
                            );
                          })()}
                        </td>
                        <td className="mono">
                          {d.totalRounds}
                          {d.extraRounds > 0 && <span className="badge badge-warn" style={{ marginLeft: 4 }}>+{d.extraRounds}</span>}
                        </td>
                        <td className="mono">
                          <strong>{d.winFlagsToday + d.loseFlagsToday}</strong>{' '}
                          <span className="card-sub">({d.winFlagsToday}/{d.loseFlagsToday})</span>
                        </td>
                        <td className="mono">{d.totalWinFlags + d.totalLoseFlags}</td>
                        <td className="mono" style={{ color: d.stakeCostFT > 0 ? 'var(--danger)' : 'var(--text-muted)' }}>
                          {d.stakeCostFT.toFixed(2)}
                        </td>
                        <td className="mono">
                          {d.matchEarnFT.toFixed(2)}
                          <div style={{ fontSize: 10, color: 'var(--text-muted)' }}>{d.matchEarnSource || '估算'}</div>
                        </td>
                        <td className="mono">
                          {d.selfLineageFT.toFixed(2)}
                          <div style={{ fontSize: 10, color: 'var(--text-muted)' }}>D+2待领</div>
                        </td>
                        <td className="mono">
                          {d.discipleAwardFT.toFixed(2)}
                          <div style={{ fontSize: 10, color: 'var(--text-muted)' }}>D+2待领</div>
                        </td>
                        <td className="mono">
                          {d.bannerReleaseFT.toFixed(2)}
                          <div style={{ fontSize: 10, color: 'var(--text-muted)' }}>{d.bannerSource || '链上'}</div>
                        </td>
                        <td className="mono">{(d.stipendFT + d.sectPrizeFT).toFixed(2)}</td>
                        <td className="mono" style={{ fontWeight: 600 }}>
                          {d.cumNetCostFT.toFixed(2)}
                        </td>
                      </tr>
                      {isOpen && (
                        <tr>
                          <td colSpan={15} style={{ padding: '10px 14px', background: 'var(--surface-2)' }}>
                            <div style={{ fontWeight: 600, fontSize: 12, marginBottom: 8 }}>
                              {d.day} 本合约下逐号明细（共 {d.accounts?.length || 0} 号）
                            </div>
                            {!d.accounts || d.accounts.length === 0 ? (
                              <div className="card-sub">该日期暂无逐号明细，点击「刷新」从链上同步</div>
                            ) : (
                              <table className="roster" style={{ background: 'var(--surface)', borderRadius: 8 }}>
                                <thead>
                                  <tr>
                                    <th>账号</th>
                                    <th>阵营 / 宗门</th>
                                    <th>当日场次</th>
                                    <th>当日中旗(胜/负)</th>
                                    <th>质押投入消耗</th>
                                    <th>助阵&amp;主帅赚币</th>
                                    <th>师承奖</th>
                                    <th>帅旗日赏</th>
                                    <th>封赏/宗门奖</th>
                                    <th>当日盈亏 (FT)</th>
                                  </tr>
                                </thead>
                                <tbody>
                                  {d.accounts.map((a) => {
                                    const aneg = a.netProfitFT < -0.0001;
                                    const apos = a.netProfitFT > 0.0001;
                                    return (
                                      <tr key={a.address}>
                                        <td>
                                          <strong>{a.label}</strong>{' '}
                                          <span className="mono card-sub">{shortAddr(a.address)}</span>
                                        </td>
                                        <td>
                                          <span className={`badge ${a.faction === '文' ? 'badge-wen' : a.faction === '武' ? 'badge-wu' : 'badge-muted'}`}>
                                            {a.faction} {a.sect > 0 ? `#${a.sect}` : ''}
                                          </span>
                                        </td>
                                        <td className="mono">{a.rounds}</td>
                                        <td className="mono">
                                          <strong>{a.winFlags + a.loseFlags}</strong>{' '}
                                          <span className="card-sub">({a.winFlags}/{a.loseFlags})</span>
                                        </td>
                                        <td className="mono" style={{ color: a.stakeCostFT > 0 ? 'var(--danger)' : 'var(--text-muted)' }}>
                                          {a.stakeCostFT.toFixed(2)}
                                        </td>
                                        <td className="mono">{a.matchEarnFT.toFixed(2)}</td>
                                        <td className="mono">{a.lineageFT.toFixed(2)}</td>
                                        <td className="mono">{a.bannerReleaseFT.toFixed(2)}</td>
                                        <td className="mono">{(a.stipendFT + a.sectPrizeFT).toFixed(2)}</td>
                                        <td
                                          className="mono"
                                          style={{
                                            fontWeight: 700,
                                            color: aneg ? 'var(--danger)' : apos ? 'var(--ok)' : 'var(--text-muted)',
                                          }}
                                        >
                                          {apos ? `+${a.netProfitFT.toFixed(2)}` : a.netProfitFT.toFixed(2)}
                                        </td>
                                      </tr>
                                    );
                                  })}
                                </tbody>
                              </table>
                            )}
                          </td>
                        </tr>
                      )}
                    </React.Fragment>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </div>

      <div className="card">
        <div className="card-header">
          <div className="card-title">最近链上操作流水</div>
        </div>
        <div className="table-wrap">
          <table className="roster">
            <thead>
              <tr>
                <th>时间</th>
                <th>类型</th>
                <th>涉及账号</th>
                <th>说明</th>
                <th>交易哈希</th>
              </tr>
            </thead>
            <tbody>
              {(view.ledger?.events || []).length === 0 ? (
                <tr><td colSpan={5} style={{ textAlign: 'center', padding: 18 }}>暂无操作流水</td></tr>
              ) : (
                view.ledger.events.slice(0, 50).map((ev, i) => (
                  <tr key={i}>
                    <td className="mono card-sub">{ev.at}</td>
                    <td><span className="badge badge-muted">{ev.category || ev.kind}</span></td>
                    <td className="mono">{ev.accounts} 号</td>
                    <td>{ev.note}</td>
                    <td className="mono">
                      {ev.txHash ? (
                        <a
                          href={`https://browser.anubispace.org/tx/${ev.txHash}`}
                          target="_blank"
                          rel="noreferrer"
                          style={{ color: 'var(--accent)' }}
                        >
                          {shortAddr(ev.txHash)}
                        </a>
                      ) : '—'}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>
    </>
    );
  };

  const renderSettingsPanel = () => (
    <>
      <div className="grid-2">
        {/* Step 1: Wallet Vault & Unlock + Derive */}
        <div className="card">
          <div className="card-header">
            <div className="card-title"><KeyRound size={16} /> 1. 本地加密密钥文件 & 派生子号</div>
            <span className={`badge ${view.locked ? 'badge-warn' : 'badge-ok'}`}>
              {view.locked ? '已锁定' : `已解锁（共 ${seats.length} 号）`}
            </span>
          </div>
          <div className="card-sub mono" style={{ marginBottom: 6, wordBreak: 'break-all' }}>
            路径：{view.vaultPath}
          </div>
          {masterAddr && (
            <div className="card-sub mono" style={{ marginBottom: 10 }}>
              主号（默认助记词第 0 号）：<strong>{masterAddr}</strong>
            </div>
          )}
          {!view.hasVault ? (
            <div className="alert alert-info" style={{ flexDirection: 'column', alignItems: 'flex-start' }}>
              <div>尚未导入主号，请在终端执行以下命令安全导入（默认取助记词第 0 号作为主号）：</div>
              <code className="mono" style={{ fontSize: 12 }}>{view.importCommands?.master || './funtang-bot -add master'}</code>
            </div>
          ) : view.locked ? (
            <div className="flex-row">
              <input
                className="input"
                type="password"
                placeholder="输入密钥文件密码解锁"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                onKeyDown={(e) => e.key === 'Enter' && act('/api/unlock', { password })}
                style={{ flex: 1 }}
              />
              <button className="btn btn-primary" onClick={() => act('/api/unlock', { password })}>
                解锁
              </button>
            </div>
          ) : (
            <div className="flex-row">
              <button className="btn" onClick={() => act('/api/vault/reload')}>重新加载密钥文件</button>
              <button className="btn btn-danger" onClick={() => act('/api/lock')}>
                <Lock size={14} /> 锁定并清除内存私钥
              </button>
            </div>
          )}

          {!view.locked && (view.mnemonicSources || []).length > 0 && (
            <div style={{ marginTop: 16, paddingTop: 12, borderTop: '1px solid var(--border)' }}>
              <div className="card-title" style={{ fontSize: 13, marginBottom: 8 }}>从已导入助记词派生子号（派生后显示在下方列表勾选）</div>
              <div className="flex-row" style={{ marginBottom: 8 }}>
                <select
                  className="select mono"
                  style={{ flex: 1 }}
                  value={deriveSource || view.mnemonicSources[0].id}
                  onChange={(e) => {
                    const id = e.target.value;
                    setDeriveSource(id);
                    const found = view.mnemonicSources.find((m) => m.id === id);
                    if (found) setDeriveFrom(found.nextIndex);
                  }}
                >
                  {view.mnemonicSources.map((src) => (
                    <option key={src.id} value={src.id}>
                      {src.label || '助记词'} ({shortAddr(src.id)}) · 下个序号 #{src.nextIndex}
                    </option>
                  ))}
                </select>
              </div>
              <div className="flex-row" style={{ marginBottom: 8 }}>
                <label className="flex-row" style={{ gap: 4 }}>
                  <span className="card-sub">起始序号</span>
                  <input className="input mono" type="number" min={0} style={{ width: 68 }} value={deriveFrom} onChange={(e) => setDeriveFrom(Number(e.target.value))} />
                </label>
                <label className="flex-row" style={{ gap: 4 }}>
                  <span className="card-sub">数量</span>
                  <input className="input mono" type="number" min={1} max={500} style={{ width: 68 }} value={deriveCount} onChange={(e) => setDeriveCount(Number(e.target.value))} />
                </label>
                <label className="flex-row" style={{ gap: 4 }}>
                  <span className="card-sub">前缀</span>
                  <input className="input" style={{ width: 64 }} value={derivePrefix} onChange={(e) => setDerivePrefix(e.target.value)} placeholder="#" />
                </label>
              </div>
              <div className="flex-row">
                <input
                  className="input"
                  type="password"
                  style={{ flex: 1 }}
                  placeholder="输入密钥文件密码以保存派生子号"
                  value={derivePassword}
                  onChange={(e) => setDerivePassword(e.target.value)}
                />
                <button
                  className="btn btn-primary btn-sm"
                  disabled={busy || !derivePassword}
                  onClick={async () => {
                    const srcId = deriveSource || view.mnemonicSources[0].id;
                    await act('/api/derive', {
                      source: srcId,
                      start: deriveFrom,
                      count: deriveCount,
                      label: derivePrefix,
                      password: derivePassword,
                    });
                    setDerivePassword('');
                    setDeriveFrom((prev) => prev + deriveCount);
                  }}
                >
                  派生子号
                </button>
              </div>
            </div>
          )}
        </div>

        {/* Step 2: Contract Deploy / Attach & Strategy */}
        <div className="card">
          <div className="card-header">
            <div className="card-title"><ShieldCheck size={16} /> 2. 部署 / 连接个人 Squad 合约</div>
            <span className={`badge ${view.contract ? 'badge-ok' : 'badge-muted'}`}>
              {view.contract ? shortAddr(view.contract) : '未连接'}
            </span>
          </div>

          <div className="card-sub" style={{ marginBottom: 8 }}>
            若子号拜主号为师，可直接点「填入主号」作为师父地址（拜师后永久不可改）：
          </div>
          <div className="flex-row" style={{ marginBottom: 10 }}>
            <input
              className="input mono"
              style={{ flex: 1 }}
              placeholder="填写师父地址 (0x...) 以部署新合约"
              value={shifuInput}
              onChange={(e) => setShifuInput(e.target.value)}
            />
            {masterAddr && (
              <button className="btn btn-sm" onClick={() => setShifuInput(masterAddr)}>
                填入主号
              </button>
            )}
            <button className="btn btn-primary" disabled={busy || view.locked || !shifuInput} onClick={() => act('/api/deploy', { shifu: shifuInput })}>
              部署合约
            </button>
          </div>

          <div className="flex-row" style={{ marginBottom: 14 }}>
            <input
              className="input mono"
              style={{ flex: 1 }}
              placeholder="或连接已有 FuntangSquad 合约地址 (0x...)"
              value={contractInput}
              onChange={(e) => setContractInput(e.target.value)}
            />
            <button className="btn" disabled={busy || view.locked || !contractInput} onClick={() => act('/api/attach', { contract: contractInput })}>
              连接合约
            </button>
          </div>

          <div style={{ paddingTop: 12, borderTop: '1px solid var(--border)' }}>
            <div className="flex-row" style={{ marginBottom: 10 }}>
              <span className="card-sub">拜师宗门策略：</span>
              <select
                className="select"
                style={{ flex: 1 }}
                value={view.settings.factionStrategy}
                onChange={(e) => updateSettings({ factionStrategy: e.target.value })}
              >
                <option value="balanced">均衡覆盖 01–24 宗门（文武各半）</option>
                <option value="wen">全员文阵（01–12 号宗门）</option>
                <option value="wu">全员武阵（13–24 号宗门）</option>
                <option value="random">链下真随机（01–24）</option>
                <option value="fixed">指定单一宗门</option>
              </select>
              {view.settings.factionStrategy === 'fixed' && (
                <input
                  className="input mono"
                  type="number"
                  min={1}
                  max={24}
                  style={{ width: 68 }}
                  value={view.settings.fixedSect}
                  onChange={(e) => updateSettings({ fixedSect: Number(e.target.value) || 1 })}
                />
              )}
            </div>
            <div className="flex-row">
              <span className="card-sub">每批账号数：</span>
              <input
                className="input mono"
                type="number"
                min={1}
                max={24}
                style={{ width: 68 }}
                value={view.settings.batchSize}
                onChange={(e) => updateSettings({ batchSize: Number(e.target.value) || 6 })}
              />
              <label className="flex-row" style={{ cursor: 'pointer', gap: 6 }}>
                <input
                  type="checkbox"
                  checked={view.settings.masterPlays}
                  onChange={(e) => updateSettings({ masterPlays: e.target.checked })}
                />
                <span>主号参与打局</span>
              </label>
            </div>
          </div>
        </div>
      </div>

      {/* Step 3: Full Derived Accounts Management & 1->2->3 Setup Flow */}
      <div className="card">
        <div className="card-header">
          <div>
            <div className="card-title">
              <Users size={16} /> 3. 派生账号管理与上链准备 · 已选 {setupSelectedList.length}/{setupGroups.total}
            </div>
            <div className="card-sub">
              先勾选本次要启用的账号（每 24 号为一组，可按组全选或取消），再依次点击下方「第一步 委托 → 第二步 写入链上名册 → 第三步 拜师并授权」
            </div>
          </div>
          <div className="flex-row">
            <button className="btn btn-sm" onClick={() => setSetupSelected(new Set(seats.map((s) => s.address)))}>全选</button>
            <button className="btn btn-sm" onClick={() => setSetupSelected(new Set(seats.filter((s) => s.address.toLowerCase() !== masterAddr.toLowerCase()).map((s) => s.address)))}>仅子号</button>
            <button className="btn btn-sm" onClick={() => setSetupSelected(new Set())}>全不选</button>
            <button className="btn btn-sm" disabled={busy || view.locked} onClick={() => act('/api/refresh')}>
              <RefreshCw size={13} /> 刷新状态
            </button>
          </div>
        </div>

        {/* 1 -> 2 -> 3 Action Bar */}
        <div className="flex-row" style={{ marginBottom: 14, padding: '10px 12px', background: 'var(--surface-2)', borderRadius: 8, border: '1px solid var(--border)' }}>
          <button
            className="btn btn-primary btn-sm"
            disabled={busy || view.locked || !view.contract || setupSelectedList.length === 0}
            onClick={() => act('/api/delegate', { who: setupSelectedList })}
          >
            第一步：EIP-7702 批量委托 ({setupSelectedList.length})
          </button>
          <button
            className="btn btn-primary btn-sm"
            disabled={busy || view.locked || !view.contract || setupSelectedList.length === 0}
            onClick={() => act('/api/roster/add', { who: setupSelectedList })}
          >
            第二步：写入链上名册 ({setupSelectedList.length})
          </button>
          <button
            className="btn btn-primary btn-sm"
            disabled={busy || view.locked || !view.contract || setupSelectedList.length === 0}
            onClick={() =>
              act('/api/prepare', {
                who: setupSelectedList,
                factionStrategy: view.settings.factionStrategy,
                fixedSect: view.settings.fixedSect,
              })
            }
          >
            第三步：拜师宗门并授权 ({setupSelectedList.length})
          </button>
          <button
            className="btn btn-danger btn-sm"
            disabled={busy || view.locked || setupSelectedList.length === 0}
            onClick={() => act('/api/delegate/revoke', { who: setupSelectedList })}
          >
            撤销委托
          </button>
          <div className="flex-row" style={{ marginLeft: 'auto', gap: 6 }}>
            <span className="card-sub">分发 FT：</span>
            <input className="input mono" style={{ width: 84 }} value={fundAmount} onChange={(e) => setFundAmount(e.target.value)} />
            <button
              className="btn btn-sm"
              disabled={busy || view.locked || !view.contract || setupSelectedList.length === 0}
              onClick={() => act('/api/fund', { who: setupSelectedList, amountEach: fundAmount })}
            >
              批量转入
            </button>
          </div>
        </div>

        <div className="table-wrap">
          <table className="roster">
            <thead>
              <tr>
                <th>勾选</th>
                <th>编号 / 标签</th>
                <th>钱包地址</th>
                <th>第一步：委托</th>
                <th>第二步：链上名册</th>
                <th>第三步：宗门 / 授权</th>
                <th>FT 余额</th>
                <th>gasDAI</th>
              </tr>
            </thead>
            <tbody>
              {setupGroups.total === 0 && (
                <tr>
                  <td colSpan={8} style={{ textAlign: 'center', padding: 20, color: 'var(--text-muted)' }}>
                    尚未导入或派生任何账号
                  </td>
                </tr>
              )}

              {setupGroups.masterItem && (
                <tr>
                  <td>
                    <input
                      type="checkbox"
                      checked={setupSelected.has(setupGroups.masterItem.seat.address)}
                      onChange={() => toggleSetupAddr(setupGroups.masterItem!.seat.address)}
                    />
                  </td>
                  <td><strong>{setupGroups.masterItem.seat.label || '主号'}</strong> <span className="badge badge-warn">主号 #0</span></td>
                  <td className="mono">{shortAddr(setupGroups.masterItem.seat.address)}</td>
                  <td><span className={`badge ${setupGroups.masterItem.delegated ? 'badge-ok' : 'badge-muted'}`}>{setupGroups.masterItem.delegated ? '已委托' : '未委托'}</span></td>
                  <td><span className={`badge ${setupGroups.masterItem.inRoster ? 'badge-ok' : 'badge-muted'}`}>{setupGroups.masterItem.inRoster ? '已入册' : '未入册'}</span></td>
                  <td>
                    {setupGroups.masterItem.sect > 0 ? <span className={`badge ${setupGroups.masterItem.faction === '文' ? 'badge-wen' : 'badge-wu'}`}>{setupGroups.masterItem.faction} · 宗门 {setupGroups.masterItem.sect}</span> : <span className="badge badge-muted">未绑宗门</span>}
                    {' '}
                    <span className={`badge ${setupGroups.masterItem.approved ? 'badge-ok' : 'badge-muted'}`}>{setupGroups.masterItem.approved ? '已授权' : '未授权'}</span>
                  </td>
                  <td className="mono">{setupGroups.masterItem.wallet}</td>
                  <td className="mono card-sub">{setupGroups.masterItem.gasBalance}</td>
                </tr>
              )}

              {setupGroups.groups.map((grp) => (
                <React.Fragment key={grp.idx}>
                  <tr className="group-row">
                    <td colSpan={8}>
                      <div className="flex-row" style={{ justifyContent: 'space-between' }}>
                        <span>
                          第 {grp.idx} 组 · {grp.items.length} 号（#{(grp.idx - 1) * 24 + 1} – #{(grp.idx - 1) * 24 + grp.items.length}）
                        </span>
                        <div className="flex-row">
                          <button
                            className="btn btn-sm"
                            onClick={() => selectGroup(setSetupSelected, grp.items.map((x) => x.seat.address))}
                          >
                            选择本组
                          </button>
                          <button
                            className="btn btn-sm"
                            onClick={() => deselectGroup(setSetupSelected, grp.items.map((x) => x.seat.address))}
                          >
                            取消本组
                          </button>
                        </div>
                      </div>
                    </td>
                  </tr>
                  {grp.items.map((item) => (
                    <tr key={item.seat.address}>
                      <td>
                        <input
                          type="checkbox"
                          checked={setupSelected.has(item.seat.address)}
                          onChange={() => toggleSetupAddr(item.seat.address)}
                        />
                      </td>
                      <td><strong>{item.seat.label || shortAddr(item.seat.address)}</strong></td>
                      <td className="mono">{shortAddr(item.seat.address)}</td>
                      <td><span className={`badge ${item.delegated ? 'badge-ok' : 'badge-muted'}`}>{item.delegated ? '已委托' : '未委托'}</span></td>
                      <td><span className={`badge ${item.inRoster ? 'badge-ok' : 'badge-muted'}`}>{item.inRoster ? '已入册' : '未入册'}</span></td>
                      <td>
                        {item.sect > 0 ? <span className={`badge ${item.faction === '文' ? 'badge-wen' : 'badge-wu'}`}>{item.faction} · 宗门 {item.sect}</span> : <span className="badge badge-muted">未绑宗门</span>}
                        {' '}
                        <span className={`badge ${item.approved ? 'badge-ok' : 'badge-muted'}`}>{item.approved ? '已授权' : '未授权'}</span>
                      </td>
                      <td className="mono">{item.wallet}</td>
                      <td className="mono card-sub">{item.gasBalance}</td>
                    </tr>
                  ))}
                </React.Fragment>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {/* Verified Official Contracts */}
      <div className="card">
        <div className="card-header">
          <div className="card-title">已核验的《凌烟阁决》官方合约（Anubis 6714）</div>
        </div>
        <div className="mono" style={{ fontSize: 12, display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(360px, 1fr))', gap: 6 }}>
          <div>FT 代币：0xFfF115A7a3c811108ec4e1a7D2272a5e862e1111</div>
          <div>对局合约：0xFf39BF97Df2C382C967adB80356D516247441111</div>
          <div>只读 Views：0xff32dBeA9D475a7Daec1C183b659d760Fb0F1111</div>
          <div>师承宗门：0xff1aa4615ce1bfde2ccdc3d32d65622db5f51111</div>
          <div>共建释放：0xFF16531051A0d5f0b708fd23734908D9c4f81111</div>
          <div>gasDAI：0x83fd06F0846d9D90B3016bF670Efe2E0B11cDe14</div>
        </div>
      </div>
    </>
  );

  const mainContent = (
    <>
      {error && (
        <div className="alert alert-error">
          <span>{error}</span>
          <button className="btn btn-sm" onClick={() => setError('')}>关闭</button>
        </div>
      )}
      {view.balanceError && (
        <div className="alert alert-error">
          <span>链上状态读取异常：{view.balanceError}</span>
        </div>
      )}
      {tab === 'run' && renderRunPanel()}
      {tab === 'ledger' && renderLedgerPanel()}
      {tab === 'settings' && renderSettingsPanel()}
    </>
  );

  // ---- Dual Theme Shell Rendering ----
  if (theme === 'dark') {
    return (
      <div className="dark-shell">
        <aside className="dark-sidebar">
          <div className="dark-brand">
            <div>
              <div className="dark-brand-title">凌烟阁决</div>
              <div className="dark-brand-sub">Funtang · EIP-7702 终端</div>
            </div>
          </div>

          <nav className="dark-nav">
            <button className={`dark-nav-btn ${tab === 'run' ? 'active' : ''}`} onClick={() => setTab('run')}>
              <Flame size={16} /> 今日运行
            </button>
            <button className={`dark-nav-btn ${tab === 'ledger' ? 'active' : ''}`} onClick={() => setTab('ledger')}>
              <BookOpen size={16} /> 收益账簿
            </button>
            <button className={`dark-nav-btn ${tab === 'settings' ? 'active' : ''}`} onClick={() => setTab('settings')}>
              <SettingsIcon size={16} /> 钱包与设置
            </button>
          </nav>

          <div style={{ marginTop: 'auto', display: 'flex', flexDirection: 'column', gap: 8 }}>
            <button className="btn" onClick={toggleTheme}>
              <Sun size={15} /> 切换玉简浅色
            </button>
            {!view.locked && (
              <button className="btn btn-danger" onClick={() => act('/api/lock')}>
                <Lock size={15} /> 锁定退出
              </button>
            )}
          </div>
        </aside>
        <main className="dark-main">{mainContent}</main>
      </div>
    );
  }

  return (
    <div className="light-shell">
      <header className="topbar">
        <div className="topbar-left">
          <span className="brand-title">凌烟阁决 · Funtang</span>
          <span className="version-pill">1.0</span>
          <div className="nav-pills">
            <button className={`nav-pill ${tab === 'run' ? 'active' : ''}`} onClick={() => setTab('run')}>
              开跑
            </button>
            <button className={`nav-pill ${tab === 'ledger' ? 'active' : ''}`} onClick={() => setTab('ledger')}>
              收益账簿
            </button>
            <button className={`nav-pill ${tab === 'settings' ? 'active' : ''}`} onClick={() => setTab('settings')}>
              设置
            </button>
          </div>
          <span className="status-pill">{view.net}</span>
          <span className="status-pill">手动模式</span>
          <span className="status-pill mono">区块 {view.block || '—'}</span>
        </div>

        <div className="topbar-right">
          <button className="btn btn-sm" onClick={toggleTheme}>
            <Moon size={14} /> 暗夜古风
          </button>
          {running && (
            <button className="btn btn-danger btn-sm" onClick={() => act('/api/batch/stop')}>
              停止并暂停
            </button>
          )}
          <button className="btn btn-sm" disabled={view.locked} onClick={() => act('/api/lock')}>
            锁定退出
          </button>
        </div>
      </header>
      {mainContent}
    </div>
  );
}
