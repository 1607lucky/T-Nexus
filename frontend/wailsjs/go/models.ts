export namespace app {
	
	export class AutoStartStatus {
	    supported: boolean;
	    enabled: boolean;
	    needsApproval: boolean;
	    target: string;
	    location: string;
	    hint?: string;
	
	    static createFrom(source: any = {}) {
	        return new AutoStartStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.supported = source["supported"];
	        this.enabled = source["enabled"];
	        this.needsApproval = source["needsApproval"];
	        this.target = source["target"];
	        this.location = source["location"];
	        this.hint = source["hint"];
	    }
	}
	export class UpdateAsset {
	    name?: string;
	    url: string;
	    size?: number;
	    sha256?: string;
	    teamId?: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateAsset(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.url = source["url"];
	        this.size = source["size"];
	        this.sha256 = source["sha256"];
	        this.teamId = source["teamId"];
	    }
	}
	export class UpdateDownloadSourceInfo {
	    label: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateDownloadSourceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	    }
	}
	export class UpdateCheckResult {
	    ok: boolean;
	    currentVersion: string;
	    latestVersion?: string;
	    hasUpdate: boolean;
	    mandatory?: boolean;
	    minSupported?: string;
	    forced?: boolean;
	    notes?: string;
	    pubDate?: string;
	    skipped?: boolean;
	    platform: string;
	    manifestUrl: string;
	    releaseUrl?: string;
	    asset?: UpdateAsset;
	    downloadSources?: UpdateDownloadSourceInfo[];
	    checkedAt?: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateCheckResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.hasUpdate = source["hasUpdate"];
	        this.mandatory = source["mandatory"];
	        this.minSupported = source["minSupported"];
	        this.forced = source["forced"];
	        this.notes = source["notes"];
	        this.pubDate = source["pubDate"];
	        this.skipped = source["skipped"];
	        this.platform = source["platform"];
	        this.manifestUrl = source["manifestUrl"];
	        this.releaseUrl = source["releaseUrl"];
	        this.asset = this.convertValues(source["asset"], UpdateAsset);
	        this.downloadSources = this.convertValues(source["downloadSources"], UpdateDownloadSourceInfo);
	        this.checkedAt = source["checkedAt"];
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class UpdateInstallResult {
	    success: boolean;
	    message: string;
	    logPath?: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateInstallResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.message = source["message"];
	        this.logPath = source["logPath"];
	    }
	}
	export class UpdateProgress {
	    stage: string;
	    received: number;
	    total: number;
	    percent: number;
	    message?: string;
	    filePath?: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateProgress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stage = source["stage"];
	        this.received = source["received"];
	        this.total = source["total"];
	        this.percent = source["percent"];
	        this.message = source["message"];
	        this.filePath = source["filePath"];
	    }
	}
	export class UpdateSettings {
	    autoCheck: boolean;
	    lastCheckedAt?: string;
	    skippedVersion?: string;
	    preferredDownloadSource?: string;
	    customProxyBase?: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.autoCheck = source["autoCheck"];
	        this.lastCheckedAt = source["lastCheckedAt"];
	        this.skippedVersion = source["skippedVersion"];
	        this.preferredDownloadSource = source["preferredDownloadSource"];
	        this.customProxyBase = source["customProxyBase"];
	    }
	}

}

export namespace approve {
	
	export class BatchResult {
	    resolved: number;
	    failed: number;
	    errors?: string[];
	
	    static createFrom(source: any = {}) {
	        return new BatchResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.resolved = source["resolved"];
	        this.failed = source["failed"];
	        this.errors = source["errors"];
	    }
	}
	export class Item {
	    id: string;
	    tool: string;
	    toolDesc?: string;
	    server: string;
	    preview: string;
	    summary: string;
	    intent?: string;
	    paramsJson?: string;
	    source: string;
	    reason?: string;
	    createdAt: string;
	    expiresAt: string;
	    remainingSecs: number;
	    isDanger: boolean;
	    pipeline?: any;
	
	    static createFrom(source: any = {}) {
	        return new Item(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.tool = source["tool"];
	        this.toolDesc = source["toolDesc"];
	        this.server = source["server"];
	        this.preview = source["preview"];
	        this.summary = source["summary"];
	        this.intent = source["intent"];
	        this.paramsJson = source["paramsJson"];
	        this.source = source["source"];
	        this.reason = source["reason"];
	        this.createdAt = source["createdAt"];
	        this.expiresAt = source["expiresAt"];
	        this.remainingSecs = source["remainingSecs"];
	        this.isDanger = source["isDanger"];
	        this.pipeline = source["pipeline"];
	    }
	}

}

export namespace audit {
	
	export class AuditEntry {
	    id?: string;
	    time: string;
	    source: string;
	    caller?: string;
	    tool: string;
	    server?: string;
	    params?: string;
	    result?: string;
	    decision?: string;
	    reason?: string;
	    ms?: number;
	    sensitiveIds?: string[];
	
	    static createFrom(source: any = {}) {
	        return new AuditEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = source["time"];
	        this.source = source["source"];
	        this.caller = source["caller"];
	        this.tool = source["tool"];
	        this.server = source["server"];
	        this.params = source["params"];
	        this.result = source["result"];
	        this.decision = source["decision"];
	        this.reason = source["reason"];
	        this.ms = source["ms"];
	        this.sensitiveIds = source["sensitiveIds"];
	    }
	}
	export class AuditFilter {
	    tool: string;
	    server: string;
	    source: string;
	    decision: string;
	    keyword: string;
	    limit: number;
	    offset: number;
	
	    static createFrom(source: any = {}) {
	        return new AuditFilter(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tool = source["tool"];
	        this.server = source["server"];
	        this.source = source["source"];
	        this.decision = source["decision"];
	        this.keyword = source["keyword"];
	        this.limit = source["limit"];
	        this.offset = source["offset"];
	    }
	}
	export class AuditStatBucket {
	    key: string;
	    count: number;
	    denied: number;
	
	    static createFrom(source: any = {}) {
	        return new AuditStatBucket(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.count = source["count"];
	        this.denied = source["denied"];
	    }
	}
	export class AuditStats {
	    days: number;
	    total: number;
	    auto: number;
	    approved: number;
	    denied: number;
	    blocked: number;
	    cancelled: number;
	    deniedRate: number;
	    avgMs: number;
	    byTool: AuditStatBucket[];
	    byServer: AuditStatBucket[];
	    byDecision: AuditStatBucket[];
	    byDay: AuditStatBucket[];
	    topReasons: AuditStatBucket[];
	
	    static createFrom(source: any = {}) {
	        return new AuditStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.days = source["days"];
	        this.total = source["total"];
	        this.auto = source["auto"];
	        this.approved = source["approved"];
	        this.denied = source["denied"];
	        this.blocked = source["blocked"];
	        this.cancelled = source["cancelled"];
	        this.deniedRate = source["deniedRate"];
	        this.avgMs = source["avgMs"];
	        this.byTool = this.convertValues(source["byTool"], AuditStatBucket);
	        this.byServer = this.convertValues(source["byServer"], AuditStatBucket);
	        this.byDecision = this.convertValues(source["byDecision"], AuditStatBucket);
	        this.byDay = this.convertValues(source["byDay"], AuditStatBucket);
	        this.topReasons = this.convertValues(source["topReasons"], AuditStatBucket);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AuditStorage {
	    entries: number;
	    bytes: number;
	    path?: string;
	
	    static createFrom(source: any = {}) {
	        return new AuditStorage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entries = source["entries"];
	        this.bytes = source["bytes"];
	        this.path = source["path"];
	    }
	}

}

export namespace backup {
	
	export class AutoFile {
	    name: string;
	    path: string;
	    size: number;
	    modTime: string;
	    location?: string;
	
	    static createFrom(source: any = {}) {
	        return new AutoFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.size = source["size"];
	        this.modTime = source["modTime"];
	        this.location = source["location"];
	    }
	}
	export class Result {
	    preImportBackup: string;
	    vaultKeyRestored: boolean;
	    needsUnlock: boolean;
	    warning: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.preImportBackup = source["preImportBackup"];
	        this.vaultKeyRestored = source["vaultKeyRestored"];
	        this.needsUnlock = source["needsUnlock"];
	        this.warning = source["warning"];
	    }
	}

}

export namespace builtinai {
	
	export class ChatMsg {
	    id: string;
	    role: string;
	    content: string;
	    reasoning?: string;
	    tool?: string;
	    toolCallId?: string;
	    toolArgs?: string;
	    approvalId?: string;
	    interrupted?: boolean;
	    toolCallsJson?: string;
	    at: string;
	
	    static createFrom(source: any = {}) {
	        return new ChatMsg(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.role = source["role"];
	        this.content = source["content"];
	        this.reasoning = source["reasoning"];
	        this.tool = source["tool"];
	        this.toolCallId = source["toolCallId"];
	        this.toolArgs = source["toolArgs"];
	        this.approvalId = source["approvalId"];
	        this.interrupted = source["interrupted"];
	        this.toolCallsJson = source["toolCallsJson"];
	        this.at = source["at"];
	    }
	}
	export class ModelProfile {
	    id: string;
	    name: string;
	    baseUrl: string;
	    model: string;
	    apiKey?: string;
	    hasApiKey: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ModelProfile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.baseUrl = source["baseUrl"];
	        this.model = source["model"];
	        this.apiKey = source["apiKey"];
	        this.hasApiKey = source["hasApiKey"];
	    }
	}
	export class Session {
	    id: string;
	    title: string;
	    createdAt: string;
	    updatedAt: string;
	    messages: ChatMsg[];
	    running: boolean;
	    pinned?: boolean;
	    truncated?: boolean;
	    lastError?: string;
	    preview?: string;
	    msgCount?: number;
	    promptTokens?: number;
	    completionTokens?: number;
	    totalTokens?: number;
	
	    static createFrom(source: any = {}) {
	        return new Session(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.messages = this.convertValues(source["messages"], ChatMsg);
	        this.running = source["running"];
	        this.pinned = source["pinned"];
	        this.truncated = source["truncated"];
	        this.lastError = source["lastError"];
	        this.preview = source["preview"];
	        this.msgCount = source["msgCount"];
	        this.promptTokens = source["promptTokens"];
	        this.completionTokens = source["completionTokens"];
	        this.totalTokens = source["totalTokens"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Settings {
	    enabled: boolean;
	    baseUrl: string;
	    model: string;
	    apiKey?: string;
	    hasApiKey: boolean;
	    activeProfileId?: string;
	    profiles?: ModelProfile[];
	    allowTools: boolean;
	    allowMutating: boolean;
	    maxRounds: number;
	    roundTimeoutSecs: number;
	    totalTimeoutSecs: number;
	    dailyChatQuota: number;
	    dailyChatUsed: number;
	    systemPrompt?: string;
	    maxMessages: number;
	    maxSessions: number;
	    defaultSystemPrompt?: string;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.baseUrl = source["baseUrl"];
	        this.model = source["model"];
	        this.apiKey = source["apiKey"];
	        this.hasApiKey = source["hasApiKey"];
	        this.activeProfileId = source["activeProfileId"];
	        this.profiles = this.convertValues(source["profiles"], ModelProfile);
	        this.allowTools = source["allowTools"];
	        this.allowMutating = source["allowMutating"];
	        this.maxRounds = source["maxRounds"];
	        this.roundTimeoutSecs = source["roundTimeoutSecs"];
	        this.totalTimeoutSecs = source["totalTimeoutSecs"];
	        this.dailyChatQuota = source["dailyChatQuota"];
	        this.dailyChatUsed = source["dailyChatUsed"];
	        this.systemPrompt = source["systemPrompt"];
	        this.maxMessages = source["maxMessages"];
	        this.maxSessions = source["maxSessions"];
	        this.defaultSystemPrompt = source["defaultSystemPrompt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class TestResult {
	    ok: boolean;
	    message: string;
	    model?: string;
	    latencyMs: number;
	
	    static createFrom(source: any = {}) {
	        return new TestResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.message = source["message"];
	        this.model = source["model"];
	        this.latencyMs = source["latencyMs"];
	    }
	}

}

export namespace clients {
	
	export class InstallOpts {
	    tokenName: string;
	    servers: string[];
	    cidrs: string[];
	
	    static createFrom(source: any = {}) {
	        return new InstallOpts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tokenName = source["tokenName"];
	        this.servers = source["servers"];
	        this.cidrs = source["cidrs"];
	    }
	}
	export class Link {
	    id: string;
	    name: string;
	    desc: string;
	    config: string;
	    linked: boolean;
	    configPath: string;
	    installed: boolean;
	    guidanceOk: boolean;
	    guidancePath: string;
	    guidanceMode: string;
	
	    static createFrom(source: any = {}) {
	        return new Link(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.desc = source["desc"];
	        this.config = source["config"];
	        this.linked = source["linked"];
	        this.configPath = source["configPath"];
	        this.installed = source["installed"];
	        this.guidanceOk = source["guidanceOk"];
	        this.guidancePath = source["guidancePath"];
	        this.guidanceMode = source["guidanceMode"];
	    }
	}

}

export namespace crypto {
	
	export class Status {
	    unlocked: boolean;
	    hasMasterPassword: boolean;
	    mode: string;
	    idleLockMinutes: number;
	    keyringBackend: string;
	    unlockFailCount: number;
	    unlockLockedUntil?: string;
	    credentialAlgo: string;
	    initError?: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.unlocked = source["unlocked"];
	        this.hasMasterPassword = source["hasMasterPassword"];
	        this.mode = source["mode"];
	        this.idleLockMinutes = source["idleLockMinutes"];
	        this.keyringBackend = source["keyringBackend"];
	        this.unlockFailCount = source["unlockFailCount"];
	        this.unlockLockedUntil = source["unlockLockedUntil"];
	        this.credentialAlgo = source["credentialAlgo"];
	        this.initError = source["initError"];
	    }
	}

}

export namespace data {
	
	export class AppSettings {
	    closeAction: string;
	    preventSleep: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.closeAction = source["closeAction"];
	        this.preventSleep = source["preventSleep"];
	    }
	}
	export class KnownHostRecord {
	    host: string;
	    port: number;
	    fingerprint: string;
	
	    static createFrom(source: any = {}) {
	        return new KnownHostRecord(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
	        this.port = source["port"];
	        this.fingerprint = source["fingerprint"];
	    }
	}
	export class ThemeSettings {
	    mode: string;
	    uiAccent: string;
	    terminalPreset: string;
	    uiFontFamily: string;
	    uiFontSize: number;
	    shellFontFamily: string;
	    shellFontSize: number;
	    shellLineHeight: number;
	
	    static createFrom(source: any = {}) {
	        return new ThemeSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.uiAccent = source["uiAccent"];
	        this.terminalPreset = source["terminalPreset"];
	        this.uiFontFamily = source["uiFontFamily"];
	        this.uiFontSize = source["uiFontSize"];
	        this.shellFontFamily = source["shellFontFamily"];
	        this.shellFontSize = source["shellFontSize"];
	        this.shellLineHeight = source["shellLineHeight"];
	    }
	}

}

export namespace database {
	
	export class Record {
	    alias: string;
	    name?: string;
	    engine: string;
	    host: string;
	    port?: number;
	    user: string;
	    database?: string;
	    sslMode?: string;
	    sshTunnel?: string;
	    aiPolicy: string;
	    aiAllowlist?: string[];
	    aiPermissions?: string[];
	    readOnly?: boolean;
	    tags?: string[];
	    password?: string;
	    hasPassword: boolean;
	    previousAlias?: string;
	
	    static createFrom(source: any = {}) {
	        return new Record(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.alias = source["alias"];
	        this.name = source["name"];
	        this.engine = source["engine"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.database = source["database"];
	        this.sslMode = source["sslMode"];
	        this.sshTunnel = source["sshTunnel"];
	        this.aiPolicy = source["aiPolicy"];
	        this.aiAllowlist = source["aiAllowlist"];
	        this.aiPermissions = source["aiPermissions"];
	        this.readOnly = source["readOnly"];
	        this.tags = source["tags"];
	        this.password = source["password"];
	        this.hasPassword = source["hasPassword"];
	        this.previousAlias = source["previousAlias"];
	    }
	}

}

export namespace guidance {
	
	export class Status {
	    ok: boolean;
	    stale: boolean;
	    path: string;
	    version: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.stale = source["stale"];
	        this.path = source["path"];
	        this.version = source["version"];
	    }
	}

}

export namespace keys {
	
	export class Accelerator {
	    Key: string;
	    Modifiers: string[];
	
	    static createFrom(source: any = {}) {
	        return new Accelerator(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Key = source["Key"];
	        this.Modifiers = source["Modifiers"];
	    }
	}

}

export namespace knowledge {
	
	export class MarketInstallResult {
	    name: string;
	    overwrote: boolean;
	    source: string;
	    sha256?: string;
	    bytes: number;
	
	    static createFrom(source: any = {}) {
	        return new MarketInstallResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.overwrote = source["overwrote"];
	        this.source = source["source"];
	        this.sha256 = source["sha256"];
	        this.bytes = source["bytes"];
	    }
	}
	export class MarketItem {
	    id: string;
	    name: string;
	    title: string;
	    description: string;
	    triggers: string[];
	    category: string;
	    url?: string;
	    sha256?: string;
	    prompt?: string;
	    installed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MarketItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.triggers = source["triggers"];
	        this.category = source["category"];
	        this.url = source["url"];
	        this.sha256 = source["sha256"];
	        this.prompt = source["prompt"];
	        this.installed = source["installed"];
	    }
	}
	export class SkillImportResult {
	    imported: string[];
	    overwritten: string[];
	    skipped: string[];
	    failed: string[];
	
	    static createFrom(source: any = {}) {
	        return new SkillImportResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.imported = source["imported"];
	        this.overwritten = source["overwritten"];
	        this.skipped = source["skipped"];
	        this.failed = source["failed"];
	    }
	}

}

export namespace mcp {
	
	export class AuditPreviewField {
	    label: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new AuditPreviewField(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.label = source["label"];
	        this.value = source["value"];
	    }
	}
	export class AuditPreview {
	    kind: string;
	    tool: string;
	    server?: string;
	    label?: string;
	    text?: string;
	    meta: AuditPreviewField[];
	    danger?: boolean;
	    note?: string;
	    pipeline?: pipeline.PipelineApprovalPreview;
	
	    static createFrom(source: any = {}) {
	        return new AuditPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.tool = source["tool"];
	        this.server = source["server"];
	        this.label = source["label"];
	        this.text = source["text"];
	        this.meta = this.convertValues(source["meta"], AuditPreviewField);
	        this.danger = source["danger"];
	        this.note = source["note"];
	        this.pipeline = this.convertValues(source["pipeline"], pipeline.PipelineApprovalPreview);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class BackupStatus {
	    lastBackupAt?: string;
	    remindDays: number;
	    due: boolean;
	    hint?: string;
	
	    static createFrom(source: any = {}) {
	        return new BackupStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lastBackupAt = source["lastBackupAt"];
	        this.remindDays = source["remindDays"];
	        this.due = source["due"];
	        this.hint = source["hint"];
	    }
	}
	export class ClientSnippet {
	    stdioJson: string;
	    httpJson: string;
	    claudeJson: string;
	    httpUrl: string;
	    httpAuth: string;
	    execPath: string;
	    httpPort: number;
	
	    static createFrom(source: any = {}) {
	        return new ClientSnippet(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stdioJson = source["stdioJson"];
	        this.httpJson = source["httpJson"];
	        this.claudeJson = source["claudeJson"];
	        this.httpUrl = source["httpUrl"];
	        this.httpAuth = source["httpAuth"];
	        this.execPath = source["execPath"];
	        this.httpPort = source["httpPort"];
	    }
	}
	export class CommandPaletteItem {
	    id: string;
	    kind: string;
	    label: string;
	    hint?: string;
	    view?: string;
	    targetId?: string;
	
	    static createFrom(source: any = {}) {
	        return new CommandPaletteItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.label = source["label"];
	        this.hint = source["hint"];
	        this.view = source["view"];
	        this.targetId = source["targetId"];
	    }
	}
	export class ConfigChangeEntry {
	    id: string;
	    time: string;
	    source: string;
	    tool: string;
	    target?: string;
	    detail?: string;
	
	    static createFrom(source: any = {}) {
	        return new ConfigChangeEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = source["time"];
	        this.source = source["source"];
	        this.tool = source["tool"];
	        this.target = source["target"];
	        this.detail = source["detail"];
	    }
	}
	export class DangerRule {
	    pattern: string;
	    label: string;
	    kind: string;
	
	    static createFrom(source: any = {}) {
	        return new DangerRule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pattern = source["pattern"];
	        this.label = source["label"];
	        this.kind = source["kind"];
	    }
	}
	export class MigrationHealth {
	    appVersion: string;
	    vaultOk: boolean;
	    vaultLocked: boolean;
	    pipelinesOk: boolean;
	    pipelineRunsOk: boolean;
	    backupDue: boolean;
	    backupHint?: string;
	    issues?: string[];
	    checkedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new MigrationHealth(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.appVersion = source["appVersion"];
	        this.vaultOk = source["vaultOk"];
	        this.vaultLocked = source["vaultLocked"];
	        this.pipelinesOk = source["pipelinesOk"];
	        this.pipelineRunsOk = source["pipelineRunsOk"];
	        this.backupDue = source["backupDue"];
	        this.backupHint = source["backupHint"];
	        this.issues = source["issues"];
	        this.checkedAt = source["checkedAt"];
	    }
	}
	export class PipelineScheduleState {
	    pipelineId: string;
	    lastFiredAt?: string;
	    lastCatchUp?: string;
	
	    static createFrom(source: any = {}) {
	        return new PipelineScheduleState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pipelineId = source["pipelineId"];
	        this.lastFiredAt = source["lastFiredAt"];
	        this.lastCatchUp = source["lastCatchUp"];
	    }
	}
	export class PolicyTemplate {
	    id: string;
	    label: string;
	    hint: string;
	    policy: string;
	    allowSudo?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PolicyTemplate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.hint = source["hint"];
	        this.policy = source["policy"];
	        this.allowSudo = source["allowSudo"];
	    }
	}
	export class PromoteSensitiveOpts {
	    id: string;
	    server: string;
	    kind: string;
	    label: string;
	    field: string;
	
	    static createFrom(source: any = {}) {
	        return new PromoteSensitiveOpts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.server = source["server"];
	        this.kind = source["kind"];
	        this.label = source["label"];
	        this.field = source["field"];
	    }
	}
	export class PromptCatalogEntry {
	    name: string;
	    title: string;
	    description: string;
	    arguments: string[];
	
	    static createFrom(source: any = {}) {
	        return new PromptCatalogEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.arguments = source["arguments"];
	    }
	}
	export class SaveInstalledOpts {
	    id?: string;
	    server: string;
	    kind: string;
	    label: string;
	    field: string;
	    value: string;
	    notes?: string;
	    expiresAt?: string;
	    public?: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new SaveInstalledOpts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.server = source["server"];
	        this.kind = source["kind"];
	        this.label = source["label"];
	        this.field = source["field"];
	        this.value = source["value"];
	        this.notes = source["notes"];
	        this.expiresAt = source["expiresAt"];
	        this.public = source["public"];
	    }
	}
	export class Status {
	    enabled: boolean;
	    autoStart: boolean;
	    online: boolean;
	    httpUrl: string;
	    httpPort: number;
	    bindLan: boolean;
	    lanUrl: string;
	    stdioPath: string;
	    tokenCount: number;
	    toolCount: number;
	    serverCount: number;
	    pendingCount: number;
	    startedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.autoStart = source["autoStart"];
	        this.online = source["online"];
	        this.httpUrl = source["httpUrl"];
	        this.httpPort = source["httpPort"];
	        this.bindLan = source["bindLan"];
	        this.lanUrl = source["lanUrl"];
	        this.stdioPath = source["stdioPath"];
	        this.tokenCount = source["tokenCount"];
	        this.toolCount = source["toolCount"];
	        this.serverCount = source["serverCount"];
	        this.pendingCount = source["pendingCount"];
	        this.startedAt = source["startedAt"];
	    }
	}
	export class TimedOutApproval {
	    id: string;
	    tool: string;
	    server: string;
	    summary: string;
	    source?: string;
	    isDanger: boolean;
	    timedOutAt: string;
	
	    static createFrom(source: any = {}) {
	        return new TimedOutApproval(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.tool = source["tool"];
	        this.server = source["server"];
	        this.summary = source["summary"];
	        this.source = source["source"];
	        this.isDanger = source["isDanger"];
	        this.timedOutAt = source["timedOutAt"];
	    }
	}
	export class TodayDigest {
	    approvalsPending: number;
	    approvalsTimedOut: number;
	    pipelineSuccess: number;
	    pipelineFailed: number;
	    mcpCalls: number;
	    configChanges: number;
	    date: string;
	
	    static createFrom(source: any = {}) {
	        return new TodayDigest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.approvalsPending = source["approvalsPending"];
	        this.approvalsTimedOut = source["approvalsTimedOut"];
	        this.pipelineSuccess = source["pipelineSuccess"];
	        this.pipelineFailed = source["pipelineFailed"];
	        this.mcpCalls = source["mcpCalls"];
	        this.configChanges = source["configChanges"];
	        this.date = source["date"];
	    }
	}
	export class ToolCatalogEntry {
	    name: string;
	    title: string;
	    kind: string;
	    scope: string;
	    description: string;
	    readOnly: boolean;
	    idempotent: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ToolCatalogEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.title = source["title"];
	        this.kind = source["kind"];
	        this.scope = source["scope"];
	        this.description = source["description"];
	        this.readOnly = source["readOnly"];
	        this.idempotent = source["idempotent"];
	    }
	}
	export class WebConsoleStatus {
	    enabled: boolean;
	    online: boolean;
	    url?: string;
	    port: number;
	    bindLan: boolean;
	    bindHost?: string;
	
	    static createFrom(source: any = {}) {
	        return new WebConsoleStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.online = source["online"];
	        this.url = source["url"];
	        this.port = source["port"];
	        this.bindLan = source["bindLan"];
	        this.bindHost = source["bindHost"];
	    }
	}

}

export namespace menu {
	
	export class MenuItem {
	    Label: string;
	    Role: number;
	    Accelerator?: keys.Accelerator;
	    Type: string;
	    Disabled: boolean;
	    Hidden: boolean;
	    Checked: boolean;
	    SubMenu?: Menu;
	
	    static createFrom(source: any = {}) {
	        return new MenuItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Label = source["Label"];
	        this.Role = source["Role"];
	        this.Accelerator = this.convertValues(source["Accelerator"], keys.Accelerator);
	        this.Type = source["Type"];
	        this.Disabled = source["Disabled"];
	        this.Hidden = source["Hidden"];
	        this.Checked = source["Checked"];
	        this.SubMenu = this.convertValues(source["SubMenu"], Menu);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Menu {
	    Items: MenuItem[];
	
	    static createFrom(source: any = {}) {
	        return new Menu(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Items = this.convertValues(source["Items"], MenuItem);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace notify {
	
	export class Notification {
	    id: string;
	    time: string;
	    level: string;
	    kind: string;
	    title: string;
	    body?: string;
	    ref?: string;
	    read: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Notification(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = source["time"];
	        this.level = source["level"];
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.body = source["body"];
	        this.ref = source["ref"];
	        this.read = source["read"];
	    }
	}

}

export namespace pipeline {
	
	export class GateVar {
	    key: string;
	    label?: string;
	    value: string;
	    required: boolean;
	
	    static createFrom(source: any = {}) {
	        return new GateVar(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.label = source["label"];
	        this.value = source["value"];
	        this.required = source["required"];
	    }
	}
	export class GateInfo {
	    runId: string;
	    pipelineId: string;
	    pipelineName?: string;
	    stage: number;
	    task: number;
	    stageName: string;
	    taskName: string;
	    message: string;
	    promptVars?: GateVar[];
	    expiresAt: string;
	    remainingSecs: number;
	
	    static createFrom(source: any = {}) {
	        return new GateInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.runId = source["runId"];
	        this.pipelineId = source["pipelineId"];
	        this.pipelineName = source["pipelineName"];
	        this.stage = source["stage"];
	        this.task = source["task"];
	        this.stageName = source["stageName"];
	        this.taskName = source["taskName"];
	        this.message = source["message"];
	        this.promptVars = this.convertValues(source["promptVars"], GateVar);
	        this.expiresAt = source["expiresAt"];
	        this.remainingSecs = source["remainingSecs"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class Schedule {
	    enabled: boolean;
	    cron: string;
	    timezone: string;
	    catchUp?: string;
	    catchUpWindowMins?: number;
	
	    static createFrom(source: any = {}) {
	        return new Schedule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.cron = source["cron"];
	        this.timezone = source["timezone"];
	        this.catchUp = source["catchUp"];
	        this.catchUpWindowMins = source["catchUpWindowMins"];
	    }
	}
	export class Task {
	    name: string;
	    type: string;
	    server?: string;
	    database?: string;
	    script?: string;
	    workdir?: string;
	    timeoutSecs?: number;
	    retry?: number;
	    continueOnFail?: boolean;
	    localPath?: string;
	    remotePath?: string;
	    s3?: string;
	    waitSecs?: number;
	    message?: string;
	    promptVars?: string[];
	    outputVar?: string;
	    url?: string;
	    method?: string;
	    expectStatus?: number;
	    intervalSecs?: number;
	    env?: Record<string, string>;
	    envNotes?: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new Task(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.server = source["server"];
	        this.database = source["database"];
	        this.script = source["script"];
	        this.workdir = source["workdir"];
	        this.timeoutSecs = source["timeoutSecs"];
	        this.retry = source["retry"];
	        this.continueOnFail = source["continueOnFail"];
	        this.localPath = source["localPath"];
	        this.remotePath = source["remotePath"];
	        this.s3 = source["s3"];
	        this.waitSecs = source["waitSecs"];
	        this.message = source["message"];
	        this.promptVars = source["promptVars"];
	        this.outputVar = source["outputVar"];
	        this.url = source["url"];
	        this.method = source["method"];
	        this.expectStatus = source["expectStatus"];
	        this.intervalSecs = source["intervalSecs"];
	        this.env = source["env"];
	        this.envNotes = source["envNotes"];
	    }
	}
	export class Stage {
	    name: string;
	    tasks: Task[];
	    mode?: string;
	    maxParallel?: number;
	    ignoreFailure?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Stage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.tasks = this.convertValues(source["tasks"], Task);
	        this.mode = source["mode"];
	        this.maxParallel = source["maxParallel"];
	        this.ignoreFailure = source["ignoreFailure"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Pipeline {
	    id: string;
	    name: string;
	    description?: string;
	    enabled: boolean;
	    allowAIRun: boolean;
	    variables?: Record<string, string>;
	    variableNotes?: Record<string, string>;
	    stages: Stage[];
	    schedule?: Schedule;
	    createdAt?: string;
	    updatedAt?: string;
	    tampered?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Pipeline(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.enabled = source["enabled"];
	        this.allowAIRun = source["allowAIRun"];
	        this.variables = source["variables"];
	        this.variableNotes = source["variableNotes"];
	        this.stages = this.convertValues(source["stages"], Stage);
	        this.schedule = this.convertValues(source["schedule"], Schedule);
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.tampered = source["tampered"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PipelineFieldDiff {
	    key: string;
	    label: string;
	    old: string;
	    new: string;
	
	    static createFrom(source: any = {}) {
	        return new PipelineFieldDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.label = source["label"];
	        this.old = source["old"];
	        this.new = source["new"];
	    }
	}
	export class PipelineMark {
	    stage: number;
	    task: number;
	    kind: string;
	    note?: string;
	    fields?: PipelineFieldDiff[];
	
	    static createFrom(source: any = {}) {
	        return new PipelineMark(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stage = source["stage"];
	        this.task = source["task"];
	        this.kind = source["kind"];
	        this.note = source["note"];
	        this.fields = this.convertValues(source["fields"], PipelineFieldDiff);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class PipelineApprovalPreview {
	    action: string;
	    pipeline: Pipeline;
	    current?: Pipeline;
	    marks: PipelineMark[];
	    oldMarks?: PipelineMark[];
	    changes: string[];
	    warnings?: string[];
	    blocked?: string;
	    fingerprint?: string;
	    note?: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new PipelineApprovalPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.pipeline = this.convertValues(source["pipeline"], Pipeline);
	        this.current = this.convertValues(source["current"], Pipeline);
	        this.marks = this.convertValues(source["marks"], PipelineMark);
	        this.oldMarks = this.convertValues(source["oldMarks"], PipelineMark);
	        this.changes = source["changes"];
	        this.warnings = source["warnings"];
	        this.blocked = source["blocked"];
	        this.fingerprint = source["fingerprint"];
	        this.note = source["note"];
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	
	export class PreflightIssue {
	    level: string;
	    stage: number;
	    task: number;
	    taskName: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new PreflightIssue(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.level = source["level"];
	        this.stage = source["stage"];
	        this.task = source["task"];
	        this.taskName = source["taskName"];
	        this.message = source["message"];
	    }
	}
	export class Preflight {
	    pipelineId: string;
	    pipelineName: string;
	    ok: boolean;
	    deep: boolean;
	    issues: PreflightIssue[];
	    checkedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new Preflight(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pipelineId = source["pipelineId"];
	        this.pipelineName = source["pipelineName"];
	        this.ok = source["ok"];
	        this.deep = source["deep"];
	        this.issues = this.convertValues(source["issues"], PreflightIssue);
	        this.checkedAt = source["checkedAt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class TaskRun {
	    name: string;
	    type: string;
	    server?: string;
	    status: string;
	    exitCode: number;
	    attempts: number;
	    output?: string;
	    error?: string;
	    startedAt?: string;
	    finishedAt?: string;
	    durationMs: number;
	
	    static createFrom(source: any = {}) {
	        return new TaskRun(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.server = source["server"];
	        this.status = source["status"];
	        this.exitCode = source["exitCode"];
	        this.attempts = source["attempts"];
	        this.output = source["output"];
	        this.error = source["error"];
	        this.startedAt = source["startedAt"];
	        this.finishedAt = source["finishedAt"];
	        this.durationMs = source["durationMs"];
	    }
	}
	export class StageRun {
	    name: string;
	    status: string;
	    tasks: TaskRun[];
	    startedAt?: string;
	    finishedAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new StageRun(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.status = source["status"];
	        this.tasks = this.convertValues(source["tasks"], TaskRun);
	        this.startedAt = source["startedAt"];
	        this.finishedAt = source["finishedAt"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Run {
	    id: string;
	    pipelineId: string;
	    pipelineName: string;
	    status: string;
	    trigger: string;
	    actor?: string;
	    overriddenVars?: string[];
	    startedAt?: string;
	    finishedAt?: string;
	    error?: string;
	    currentStage?: string;
	    stages: StageRun[];
	
	    static createFrom(source: any = {}) {
	        return new Run(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.pipelineId = source["pipelineId"];
	        this.pipelineName = source["pipelineName"];
	        this.status = source["status"];
	        this.trigger = source["trigger"];
	        this.actor = source["actor"];
	        this.overriddenVars = source["overriddenVars"];
	        this.startedAt = source["startedAt"];
	        this.finishedAt = source["finishedAt"];
	        this.error = source["error"];
	        this.currentStage = source["currentStage"];
	        this.stages = this.convertValues(source["stages"], StageRun);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class RunSummary {
	    id: string;
	    pipelineId: string;
	    pipelineName: string;
	    status: string;
	    trigger: string;
	    actor?: string;
	    overriddenVars?: string[];
	    startedAt?: string;
	    finishedAt?: string;
	    currentStage?: string;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new RunSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.pipelineId = source["pipelineId"];
	        this.pipelineName = source["pipelineName"];
	        this.status = source["status"];
	        this.trigger = source["trigger"];
	        this.actor = source["actor"];
	        this.overriddenVars = source["overriddenVars"];
	        this.startedAt = source["startedAt"];
	        this.finishedAt = source["finishedAt"];
	        this.currentStage = source["currentStage"];
	        this.error = source["error"];
	    }
	}
	
	export class SchedulePreview {
	    valid: boolean;
	    error?: string;
	    next: string[];
	
	    static createFrom(source: any = {}) {
	        return new SchedulePreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.valid = source["valid"];
	        this.error = source["error"];
	        this.next = source["next"];
	    }
	}
	
	
	

}

export namespace proxysettings {
	
	export class Settings {
	    mode: string;
	    type: string;
	    host?: string;
	    port?: number;
	    user?: string;
	    password?: string;
	    hasPassword: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.type = source["type"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.password = source["password"];
	        this.hasPassword = source["hasPassword"];
	    }
	}

}

export namespace s3 {
	
	export class S3PresignResult {
	    alias: string;
	    bucket: string;
	    key: string;
	    method: string;
	    url: string;
	    expiresIn: number;
	    expiresAt: string;
	
	    static createFrom(source: any = {}) {
	        return new S3PresignResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.alias = source["alias"];
	        this.bucket = source["bucket"];
	        this.key = source["key"];
	        this.method = source["method"];
	        this.url = source["url"];
	        this.expiresIn = source["expiresIn"];
	        this.expiresAt = source["expiresAt"];
	    }
	}
	export class S3Storage {
	    alias: string;
	    name?: string;
	    vendor?: string;
	    endpoint: string;
	    region?: string;
	    bucket: string;
	    accessKeyId: string;
	    pathStyle: boolean;
	    bucketInEndpoint: boolean;
	    useSSL: boolean;
	    tags?: string[];
	    secretKey?: string;
	    hasSecretKey: boolean;
	    previousAlias?: string;
	
	    static createFrom(source: any = {}) {
	        return new S3Storage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.alias = source["alias"];
	        this.name = source["name"];
	        this.vendor = source["vendor"];
	        this.endpoint = source["endpoint"];
	        this.region = source["region"];
	        this.bucket = source["bucket"];
	        this.accessKeyId = source["accessKeyId"];
	        this.pathStyle = source["pathStyle"];
	        this.bucketInEndpoint = source["bucketInEndpoint"];
	        this.useSSL = source["useSSL"];
	        this.tags = source["tags"];
	        this.secretKey = source["secretKey"];
	        this.hasSecretKey = source["hasSecretKey"];
	        this.previousAlias = source["previousAlias"];
	    }
	}

}

export namespace servers {
	
	export class Record {
	    alias: string;
	    name?: string;
	    host?: string;
	    port?: number;
	    user?: string;
	    os?: string;
	    keyFile?: string;
	    aiPolicy: string;
	    aiAllowlist?: string[];
	    aiAllowSudo?: boolean;
	    tags?: string[];
	    jumpHost?: string;
	    proxy: proxysettings.Settings;
	    password?: string;
	    keyPassphrase?: string;
	    hasPassword: boolean;
	    hasKeyPassphrase: boolean;
	    previousAlias?: string;
	
	    static createFrom(source: any = {}) {
	        return new Record(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.alias = source["alias"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.os = source["os"];
	        this.keyFile = source["keyFile"];
	        this.aiPolicy = source["aiPolicy"];
	        this.aiAllowlist = source["aiAllowlist"];
	        this.aiAllowSudo = source["aiAllowSudo"];
	        this.tags = source["tags"];
	        this.jumpHost = source["jumpHost"];
	        this.proxy = this.convertValues(source["proxy"], proxysettings.Settings);
	        this.password = source["password"];
	        this.keyPassphrase = source["keyPassphrase"];
	        this.hasPassword = source["hasPassword"];
	        this.hasKeyPassphrase = source["hasKeyPassphrase"];
	        this.previousAlias = source["previousAlias"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace settings {
	
	export class Settings {
	    enabled: boolean;
	    autoStart: boolean;
	    httpPort: number;
	    bindLan: boolean;
	    aiMode: string;
	    armedUntil?: string;
	    emergencyStop: boolean;
	    auditRetentionDays: number;
	    approvalTimeoutSecs?: number;
	    rateLimitPerMin: number;
	    dailyCallQuota: number;
	    approvalRememberMins: number;
	    pipelineMaxConcurrent: number;
	    notifyBlocked: boolean;
	    notifyPipelineFail: boolean;
	    backupRemindDays: number;
	    backupLabel?: string;
	    lastBackupAt?: string;
	    autoBackupEnabled: boolean;
	    autoBackupTarget?: string;
	    autoBackupDir?: string;
	    autoBackupS3Alias?: string;
	    autoBackupS3Prefix?: string;
	    autoBackupIntervalDays: number;
	    autoBackupIncludeAudit: boolean;
	    autoBackupKeep: number;
	    lastSeenAppVersion?: string;
	    outboundAllowlistDisabled: boolean;
	    outboundHosts: string[];
	    redactionTTLDays: number;
	    customDangerPatterns: string[];
	    proxy: proxysettings.Settings;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.autoStart = source["autoStart"];
	        this.httpPort = source["httpPort"];
	        this.bindLan = source["bindLan"];
	        this.aiMode = source["aiMode"];
	        this.armedUntil = source["armedUntil"];
	        this.emergencyStop = source["emergencyStop"];
	        this.auditRetentionDays = source["auditRetentionDays"];
	        this.approvalTimeoutSecs = source["approvalTimeoutSecs"];
	        this.rateLimitPerMin = source["rateLimitPerMin"];
	        this.dailyCallQuota = source["dailyCallQuota"];
	        this.approvalRememberMins = source["approvalRememberMins"];
	        this.pipelineMaxConcurrent = source["pipelineMaxConcurrent"];
	        this.notifyBlocked = source["notifyBlocked"];
	        this.notifyPipelineFail = source["notifyPipelineFail"];
	        this.backupRemindDays = source["backupRemindDays"];
	        this.backupLabel = source["backupLabel"];
	        this.lastBackupAt = source["lastBackupAt"];
	        this.autoBackupEnabled = source["autoBackupEnabled"];
	        this.autoBackupTarget = source["autoBackupTarget"];
	        this.autoBackupDir = source["autoBackupDir"];
	        this.autoBackupS3Alias = source["autoBackupS3Alias"];
	        this.autoBackupS3Prefix = source["autoBackupS3Prefix"];
	        this.autoBackupIntervalDays = source["autoBackupIntervalDays"];
	        this.autoBackupIncludeAudit = source["autoBackupIncludeAudit"];
	        this.autoBackupKeep = source["autoBackupKeep"];
	        this.lastSeenAppVersion = source["lastSeenAppVersion"];
	        this.outboundAllowlistDisabled = source["outboundAllowlistDisabled"];
	        this.outboundHosts = source["outboundHosts"];
	        this.redactionTTLDays = source["redactionTTLDays"];
	        this.customDangerPatterns = source["customDangerPatterns"];
	        this.proxy = this.convertValues(source["proxy"], proxysettings.Settings);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace token {
	
	export class IssueOpts {
	    name: string;
	    client: string;
	    servers: string[];
	    databases: string[];
	    cidrs: string[];
	
	    static createFrom(source: any = {}) {
	        return new IssueOpts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.client = source["client"];
	        this.servers = source["servers"];
	        this.databases = source["databases"];
	        this.cidrs = source["cidrs"];
	    }
	}
	export class IssuedToken {
	    id: string;
	    name: string;
	    client: string;
	    servers: string[];
	    databases: string[];
	    cidrs: string[];
	    deniedTools?: string[];
	    createdAt: string;
	    lastUsedAt?: string;
	    calls: number;
	    token: string;
	
	    static createFrom(source: any = {}) {
	        return new IssuedToken(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.client = source["client"];
	        this.servers = source["servers"];
	        this.databases = source["databases"];
	        this.cidrs = source["cidrs"];
	        this.deniedTools = source["deniedTools"];
	        this.createdAt = source["createdAt"];
	        this.lastUsedAt = source["lastUsedAt"];
	        this.calls = source["calls"];
	        this.token = source["token"];
	    }
	}
	export class Token {
	    id: string;
	    name: string;
	    client: string;
	    servers: string[];
	    databases: string[];
	    cidrs: string[];
	    deniedTools?: string[];
	    createdAt: string;
	    lastUsedAt?: string;
	    calls: number;
	
	    static createFrom(source: any = {}) {
	        return new Token(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.client = source["client"];
	        this.servers = source["servers"];
	        this.databases = source["databases"];
	        this.cidrs = source["cidrs"];
	        this.deniedTools = source["deniedTools"];
	        this.createdAt = source["createdAt"];
	        this.lastUsedAt = source["lastUsedAt"];
	        this.calls = source["calls"];
	    }
	}
	export class UpdateTokenOpts {
	    id: string;
	    name: string;
	    servers: string[];
	    databases: string[];
	    cidrs: string[];
	    deniedTools: string[];
	
	    static createFrom(source: any = {}) {
	        return new UpdateTokenOpts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.servers = source["servers"];
	        this.databases = source["databases"];
	        this.cidrs = source["cidrs"];
	        this.deniedTools = source["deniedTools"];
	    }
	}

}

export namespace web {
	
	export class ConsoleSettings {
	    enabled: boolean;
	    httpPort: number;
	    bindLan: boolean;
	    bindHost?: string;
	    publicOrigin?: string;
	    rpId?: string;
	    requirePasskey: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ConsoleSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.httpPort = source["httpPort"];
	        this.bindLan = source["bindLan"];
	        this.bindHost = source["bindHost"];
	        this.publicOrigin = source["publicOrigin"];
	        this.rpId = source["rpId"];
	        this.requirePasskey = source["requirePasskey"];
	    }
	}
	export class SessionView {
	    id: string;
	    fingerprint: string;
	    device?: string;
	    createdAt: string;
	    lastSeenAt: string;
	    expiresAt: string;
	    userAgent?: string;
	    remoteIp?: string;
	    current: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SessionView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.fingerprint = source["fingerprint"];
	        this.device = source["device"];
	        this.createdAt = source["createdAt"];
	        this.lastSeenAt = source["lastSeenAt"];
	        this.expiresAt = source["expiresAt"];
	        this.userAgent = source["userAgent"];
	        this.remoteIp = source["remoteIp"];
	        this.current = source["current"];
	    }
	}
	export class UserView {
	    id: string;
	    username: string;
	    displayName?: string;
	    enabled: boolean;
	    isAdmin: boolean;
	    webhookUrl?: string;
	    notifyFormat?: string;
	    hasWebhookSecret: boolean;
	    notifyOnApproval: boolean;
	    notifyOnGate: boolean;
	    hasWebAuthn: boolean;
	    passkeyCount: number;
	    createdAt: string;
	    updatedAt: string;
	
	    static createFrom(source: any = {}) {
	        return new UserView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.username = source["username"];
	        this.displayName = source["displayName"];
	        this.enabled = source["enabled"];
	        this.isAdmin = source["isAdmin"];
	        this.webhookUrl = source["webhookUrl"];
	        this.notifyFormat = source["notifyFormat"];
	        this.hasWebhookSecret = source["hasWebhookSecret"];
	        this.notifyOnApproval = source["notifyOnApproval"];
	        this.notifyOnGate = source["notifyOnGate"];
	        this.hasWebAuthn = source["hasWebAuthn"];
	        this.passkeyCount = source["passkeyCount"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	    }
	}

}

