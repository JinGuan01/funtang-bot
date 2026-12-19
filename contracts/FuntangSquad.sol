// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

interface IFuntangArena {
    function joinGame() external;
    function joinGameWithRewards(uint256 arenaAmount) external;
    function entryFee() external view returns (uint256);
    function currentGameId() external view returns (uint64);
    function oldestUnsettledGameId() external view returns (uint64);
    function getWaitingCount() external view returns (uint256);
    function inQueue(address player) external view returns (bool);
    function hasJoined(address player) external view returns (bool);
    function getStamina(address player) external view returns (uint256);
    function paused() external view returns (bool);
    function rewardLedger() external view returns (address);
    function bannerLedger() external view returns (address);
    function sectLedger() external view returns (address);
    function lineageLedger() external view returns (address);
    function stipendLedger() external view returns (address);
}

interface IFuntangViews {
    function getSectPrizePool() external view returns (uint256);
    function getStipendPool() external view returns (uint256);
}

interface IFuntangRegistry {
    function bind(uint8 sect, address master) external;
    function masterOf(address apprentice) external view returns (address);
    function sectOf(address apprentice) external view returns (uint8);
}

interface IFuntangVesting {
    function claim() external;
    function getClaimable(address account) external view returns (uint256);
}

interface IRewardLedger {
    function claimArenaRewards() external;
    function arenaClaimableOf(address player) external view returns (uint256);
}

interface IBannerLedger {
    function claimMiningRights() external;
    function activeCountOf(address player) external view returns (uint256);
    function bannerCountOf(address player) external view returns (uint256);
    function gamesPlayedOnDayOf(address player, uint256 day) external view returns (uint256);
    function obtainedBannerCountByDayOf(address player, uint256 day) external view returns (uint256);
}

interface ISectLedger {
    function claimSectRewards() external;
    function sectClaimableOf(address player) external view returns (uint256);
}

interface ILineageLedger {
    function claimLineageRewards() external returns (uint256 amount);
    function lineageClaimableOf(address player) external view returns (uint256);
    function lineagePeriod(address player, uint256 day)
        external
        view
        returns (uint256 earned, uint256 unlockGames, uint256 unlocked);
}

interface IStipendLedger {
    function claimStipend() external returns (uint256);
}

interface IERC20 {
    function balanceOf(address) external view returns (uint256);
    function transfer(address to, uint256 value) external returns (bool);
    function approve(address spender, uint256 value) external returns (bool);
    function allowance(address owner, address spender) external view returns (uint256);
}

/// @title FuntangSquad
/// @notice EIP-7702 delegation target for multi-wallet automation on 《凌烟阁决》(Funtang / FT) on Anubis Mainnet (6714).
contract FuntangSquad {
    IFuntangArena public immutable ARENA;
    IFuntangViews public immutable VIEWS;
    IERC20 public immutable TOKEN;
    IFuntangRegistry public immutable REGISTRY;
    IFuntangVesting public immutable VESTING;
    IERC20 public immutable GAS_TOKEN;

    IRewardLedger public immutable REWARD_LEDGER;
    IBannerLedger public immutable BANNER_LEDGER;
    ISectLedger public immutable SECT_LEDGER;
    ILineageLedger public immutable LINEAGE_LEDGER;
    IStipendLedger public immutable STIPEND_LEDGER;

    address public immutable MASTER;
    address public immutable SHIFU;
    address public immutable IMPL;
    bytes32 public immutable DELEGATION_CODEHASH;

    address[] public members;
    mapping(address => bool) public isMember;
    mapping(address => uint256) public lastGameOf;

    uint256 public constant MIN_APPROVAL = 10_000e18;

    error NotMaster();
    error NotSelf();
    error ZeroAddress();
    error InvalidInput();
    error TransferFailed();
    error NotDelegated(address who);
    error CouldNotEnter(address who);

    event MembersAdded(uint256 count);
    event MemberRemoved(address who);
    event RoundPlayed(uint256 funded, uint256 creditUsed, uint256 entered);
    event CategoryClaimed(uint8 category, uint256 accounts, uint256 swept);
    event WalletsFunded(uint256 amountEach, uint256 total);
    event GasSwept(uint256 total);

    receive() external payable {}

    modifier onlyMaster() {
        if (msg.sender != MASTER) revert NotMaster();
        _;
    }

    modifier onlySelf() {
        if (msg.sender != address(this) || address(this) != MASTER) revert NotSelf();
        _;
    }

    constructor(
        address arena,
        address views,
        address token,
        address registry,
        address vesting,
        address gasToken,
        address master,
        address shifu
    ) {
        if (
            arena == address(0) || views == address(0) || token == address(0) || registry == address(0)
                || vesting == address(0) || gasToken == address(0) || master == address(0) || shifu == address(0)
        ) revert ZeroAddress();

        ARENA = IFuntangArena(arena);
        VIEWS = IFuntangViews(views);
        TOKEN = IERC20(token);
        REGISTRY = IFuntangRegistry(registry);
        VESTING = IFuntangVesting(vesting);
        GAS_TOKEN = IERC20(gasToken);

        REWARD_LEDGER = IRewardLedger(IFuntangArena(arena).rewardLedger());
        BANNER_LEDGER = IBannerLedger(IFuntangArena(arena).bannerLedger());
        SECT_LEDGER = ISectLedger(IFuntangArena(arena).sectLedger());
        LINEAGE_LEDGER = ILineageLedger(IFuntangArena(arena).lineageLedger());
        STIPEND_LEDGER = IStipendLedger(IFuntangArena(arena).stipendLedger());

        MASTER = master;
        SHIFU = shifu;
        IMPL = address(this);
        DELEGATION_CODEHASH = keccak256(abi.encodePacked(bytes3(0xef0100), address(this)));
    }

    function isDelegated(address who) public view returns (bool) {
        return who.codehash == DELEGATION_CODEHASH;
    }

    function memberCount() external view returns (uint256) {
        return members.length;
    }

    function allMembers() external view returns (address[] memory) {
        return members;
    }

    function addMembers(address[] calldata who) external onlySelf {
        uint256 added;
        for (uint256 i; i < who.length; ++i) {
            address a = who[i];
            if (a == address(0) || isMember[a]) continue;
            isMember[a] = true;
            members.push(a);
            ++added;
        }
        emit MembersAdded(added);
    }

    function removeMember(address who) external onlySelf {
        uint256 n = members.length;
        for (uint256 i; i < n; ++i) {
            if (members[i] != who) continue;
            members[i] = members[n - 1];
            members.pop();
            isMember[who] = false;
            emit MemberRemoved(who);
            return;
        }
    }

    // ---- Member-side actions (called by MASTER via EIP-7702) ----

    function bindSect(uint8 sect) external onlyMaster {
        REGISTRY.bind(sect, SHIFU);
    }

    function approveArena(uint256 value) external onlyMaster {
        if (!TOKEN.approve(address(ARENA), value)) revert TransferFailed();
    }

    function enterWithCredit(uint256 credit) external onlyMaster {
        if (credit > 0) {
            ARENA.joinGameWithRewards(credit);
        } else {
            ARENA.joinGame();
        }
    }

    function claimArenaOnly() external onlyMaster {
        REWARD_LEDGER.claimArenaRewards();
    }

    function claimBannerOnly() external onlyMaster {
        BANNER_LEDGER.claimMiningRights();
    }

    function claimSectOnly() external onlyMaster {
        SECT_LEDGER.claimSectRewards();
    }

    function claimLineageOnly() external onlyMaster {
        LINEAGE_LEDGER.claimLineageRewards();
    }

    function claimStipendOnly() external onlyMaster {
        STIPEND_LEDGER.claimStipend();
    }

    function claimVestingOnly() external onlyMaster {
        VESTING.claim();
    }

    function _sweepToMaster(uint256 beforeMaster) private returns (uint256 gained) {
        if (address(this) == MASTER) {
            uint256 now_ = TOKEN.balanceOf(MASTER);
            return now_ > beforeMaster ? now_ - beforeMaster : 0;
        }
        gained = TOKEN.balanceOf(address(this));
        if (gained != 0 && !TOKEN.transfer(MASTER, gained)) revert TransferFailed();
    }

    function _heldMaster() private view returns (uint256) {
        return address(this) == MASTER ? TOKEN.balanceOf(MASTER) : 0;
    }

    function sweep() external onlyMaster returns (uint256 sent) {
        sent = _sweepToMaster(_heldMaster());
    }

    function sweepGas() external onlyMaster returns (uint256 sent) {
        if (address(this) == MASTER) return 0;
        sent = GAS_TOKEN.balanceOf(address(this));
        if (sent == 0) return 0;
        if (!GAS_TOKEN.transfer(MASTER, sent)) revert TransferFailed();
    }

    function claimCategory(uint8 category, bool doSweep) external onlyMaster returns (uint256 sent) {
        uint256 beforeMaster = _heldMaster();
        if (category == 0 || category == 1) {
            try REWARD_LEDGER.claimArenaRewards() {} catch {}
        }
        if (category == 0 || category == 2) {
            try BANNER_LEDGER.claimMiningRights() {} catch {}
        }
        if (category == 0 || category == 3) {
            try SECT_LEDGER.claimSectRewards() {} catch {}
        }
        if (category == 0 || category == 4) {
            try LINEAGE_LEDGER.claimLineageRewards() {} catch {}
        }
        if (category == 0 || category == 5) {
            try STIPEND_LEDGER.claimStipend() {} catch {}
        }
        if (category == 0 || category == 6) {
            try VESTING.claim() {} catch {}
        }
        if (doSweep) {
            sent = _sweepToMaster(beforeMaster);
        }
    }

    // ---- Master-side batch coordinators (called via master self-call) ----

    /// @notice Bind sects (0..11 文阵, 12..23 武阵) & approve Arena for selected members.
    function prepareWithSects(address[] calldata who, uint8[] calldata sects)
        external
        onlySelf
        returns (uint256 bound, uint256 approved)
    {
        if (who.length != sects.length) revert InvalidInput();
        for (uint256 i; i < who.length; ++i) {
            address k = who[i];
            if (!isDelegated(k)) continue;
            if (REGISTRY.masterOf(k) == address(0) && sects[i] < 24) {
                try FuntangSquad(payable(k)).bindSect(sects[i]) {
                    unchecked {
                        ++bound;
                    }
                } catch {}
            }
            if (TOKEN.allowance(k, address(ARENA)) < MIN_APPROVAL) {
                try FuntangSquad(payable(k)).approveArena(type(uint256).max) {
                    unchecked {
                        ++approved;
                    }
                } catch {}
            }
        }
    }

    function _seatOne(address k) private returns (uint256 funded, uint256 creditUsed, bool entered) {
        if (!isDelegated(k)) return (0, 0, false);
        if (ARENA.inQueue(k)) return (0, 0, false);
        if (ARENA.getStamina(k) == 0) return (0, 0, false);

        uint256 fee = ARENA.entryFee();
        uint256 claimable = REWARD_LEDGER.arenaClaimableOf(k);
        uint256 useCredit = claimable >= fee ? fee : claimable;
        uint256 cashNeeded = fee - useCredit;

        if (cashNeeded > 0 && k != MASTER) {
            uint256 bal = TOKEN.balanceOf(k);
            if (bal < cashNeeded) {
                funded = cashNeeded - bal;
                if (!TOKEN.transfer(k, funded)) revert TransferFailed();
            }
        }

        uint256 gid = ARENA.currentGameId();
        try FuntangSquad(payable(k)).enterWithCredit(useCredit) {
            lastGameOf[k] = gid;
            creditUsed = useCredit;
            entered = true;
        } catch {}
    }

    function playOne(address who) external onlySelf returns (uint256 funded, uint256 creditUsed, bool entered) {
        if (!isDelegated(who)) revert NotDelegated(who);
        (funded, creditUsed, entered) = _seatOne(who);
        if (!entered) revert CouldNotEnter(who);
        emit RoundPlayed(funded, creditUsed, 1);
    }

    function playSome(address[] calldata who)
        external
        onlySelf
        returns (uint256 funded, uint256 creditUsed, uint256 entered)
    {
        for (uint256 i; i < who.length; ++i) {
            address k = who[i];
            if (!isMember[k]) continue;
            (uint256 f, uint256 c, bool ok) = _seatOne(k);
            funded += f;
            creditUsed += c;
            if (ok) {
                unchecked {
                    ++entered;
                }
            }
        }
        emit RoundPlayed(funded, creditUsed, entered);
    }

    /// @notice Claim rewards for selected accounts.
    /// @param category 0=all, 1=arena, 2=banner, 3=sect, 4=lineage, 5=stipend, 6=vesting
    /// @param doSweep if true, also sweep all FT balance of sub-accounts back to MASTER
    function claimCategorySome(address[] calldata who, uint8 category, bool doSweep)
        external
        onlySelf
        returns (uint256 totalSwept)
    {
        uint256 n;
        for (uint256 i; i < who.length; ++i) {
            address k = who[i];
            if (!isMember[k] || !isDelegated(k)) continue;
            try FuntangSquad(payable(k)).claimCategory(category, doSweep) returns (uint256 sent) {
                totalSwept += sent;
                unchecked {
                    ++n;
                }
            } catch {}
        }
        emit CategoryClaimed(category, n, totalSwept);
    }

    function fundSome(address[] calldata who, uint256 amountEach) external onlySelf returns (uint256 total) {
        if (amountEach == 0 || who.length == 0) revert InvalidInput();
        for (uint256 i; i < who.length; ++i) {
            address k = who[i];
            if (k == MASTER) continue;
            if (!isMember[k] || !isDelegated(k)) revert NotDelegated(k);
            for (uint256 j; j < i; ++j) {
                if (who[j] == k) revert InvalidInput();
            }
            if (!TOKEN.transfer(k, amountEach)) revert TransferFailed();
            total += amountEach;
        }
        if (total == 0) revert InvalidInput();
        emit WalletsFunded(amountEach, total);
    }

    function sweepGasSome(address[] calldata who) external onlySelf returns (uint256 total) {
        uint256 n = who.length;
        bool all = n == 0;
        if (all) n = members.length;
        for (uint256 i; i < n; ++i) {
            address k = all ? members[i] : who[i];
            if (!isMember[k] || !isDelegated(k)) continue;
            if (GAS_TOKEN.balanceOf(k) == 0) continue;
            try FuntangSquad(payable(k)).sweepGas() returns (uint256 sent) {
                total += sent;
            } catch {}
        }
        emit GasSwept(total);
    }

    // ---- Read-only Dashboard Views ----

    struct Pulse {
        uint256 wallet;
        uint256 gasBalance;
        uint256 allowance;
        uint256 arenaClaimable;
        uint256 sectClaimable;
        uint256 lineageClaimable;
        uint256 vestingClaimable;
        uint256 stamina;
        uint256 matchesToday;
        uint256 activeBanners;
        uint256 totalBanners;
        uint256 todayNewBanners;
        uint256 lineageUnlockGames;
        uint256 lastGame;
        uint8 sect;
        address mentor;
        bool delegated;
        bool inQueue;
        bool hasJoined;
    }

    function pulse(address who) external view returns (Pulse memory p) {
        uint256 today = block.timestamp / 86400;
        p.wallet = TOKEN.balanceOf(who);
        p.gasBalance = GAS_TOKEN.balanceOf(who);
        p.allowance = TOKEN.allowance(who, address(ARENA));
        p.arenaClaimable = REWARD_LEDGER.arenaClaimableOf(who);
        p.sectClaimable = SECT_LEDGER.sectClaimableOf(who);
        p.lineageClaimable = LINEAGE_LEDGER.lineageClaimableOf(who);
        p.vestingClaimable = VESTING.getClaimable(who);
        p.stamina = ARENA.getStamina(who);
        p.matchesToday = BANNER_LEDGER.gamesPlayedOnDayOf(who, today);
        p.activeBanners = BANNER_LEDGER.activeCountOf(who);
        p.totalBanners = BANNER_LEDGER.bannerCountOf(who);
        p.todayNewBanners = BANNER_LEDGER.obtainedBannerCountByDayOf(who, today);
        if (today > 0) {
            (, uint256 unlockGames,) = LINEAGE_LEDGER.lineagePeriod(who, today - 1);
            p.lineageUnlockGames = unlockGames;
        }
        p.lastGame = lastGameOf[who];
        p.sect = REGISTRY.sectOf(who);
        p.mentor = REGISTRY.masterOf(who);
        p.delegated = isDelegated(who);
        p.inQueue = ARENA.inQueue(who);
        p.hasJoined = ARENA.hasJoined(who);
    }

    function overview()
        external
        view
        returns (
            uint256 totalMembers,
            uint256 upgraded,
            uint256 currentGameId,
            uint256 waitingCount,
            uint256 oldestUnsettled,
            uint256 entryFee,
            uint256 sectPrizePool,
            uint256 stipendPool,
            uint256 masterBalance,
            uint256 masterGas
        )
    {
        totalMembers = members.length;
        for (uint256 i; i < totalMembers; ++i) {
            if (isDelegated(members[i])) ++upgraded;
        }
        currentGameId = ARENA.currentGameId();
        waitingCount = ARENA.getWaitingCount();
        oldestUnsettled = ARENA.oldestUnsettledGameId();
        entryFee = ARENA.entryFee();
        sectPrizePool = VIEWS.getSectPrizePool();
        stipendPool = VIEWS.getStipendPool();
        masterBalance = TOKEN.balanceOf(MASTER);
        masterGas = GAS_TOKEN.balanceOf(MASTER);
    }

    struct ConfigView {
        address arena;
        address views;
        address token;
        address registry;
        address vesting;
        address gasToken;
        address rewardLedger;
        address bannerLedger;
        address sectLedger;
        address lineageLedger;
        address stipendLedger;
        address shifu;
        address master;
        address delegationTarget;
    }

    function config() external view returns (ConfigView memory c) {
        c.arena = address(ARENA);
        c.views = address(VIEWS);
        c.token = address(TOKEN);
        c.registry = address(REGISTRY);
        c.vesting = address(VESTING);
        c.gasToken = address(GAS_TOKEN);
        c.rewardLedger = address(REWARD_LEDGER);
        c.bannerLedger = address(BANNER_LEDGER);
        c.sectLedger = address(SECT_LEDGER);
        c.lineageLedger = address(LINEAGE_LEDGER);
        c.stipendLedger = address(STIPEND_LEDGER);
        c.shifu = SHIFU;
        c.master = MASTER;
        c.delegationTarget = IMPL;
    }
}
