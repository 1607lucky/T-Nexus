export namespace app {
	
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
	    }
	}

}

export namespace data {
	
	export class AppSettings {
	    closeAction: string;
	
	    static createFrom(source: any = {}) {
	        return new AppSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.closeAction = source["closeAction"];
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

export namespace mcp {
	
	export class ApprovalItem {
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
	
	    static createFrom(source: any = {}) {
	        return new ApprovalItem(source);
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
	    }
	}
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
	export class ClientLink {
	    id: string;
	    name: string;
	    desc: string;
	    config: string;
	    linked: boolean;
	    configPath: string;
	    installed: boolean;
	    guidanceOk: boolean;
	    guidancePath: string;
	
	    static createFrom(source: any = {}) {
	        return new ClientLink(source);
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
	    }
	}
	export class ClientSnippet {
	    stdioJson: string;
	    httpJson: string;
	    claudeJson: string;
	    httpUrl: string;
	    httpAuth: string;
	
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
	export class Database {
	    alias: string;
	    name?: string;
	    engine: string;
	    host: string;
	    port?: number;
	    user: string;
	    database?: string;
	    sslMode?: string;
	    aiPolicy: string;
	    aiAllowlist?: string[];
	    aiPermissions?: string[];
	    readOnly?: boolean;
	    tags?: string[];
	    password?: string;
	    hasPassword: boolean;
	    previousAlias?: string;
	
	    static createFrom(source: any = {}) {
	        return new Database(source);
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
	export class GuidanceStatus {
	    ok: boolean;
	    stale: boolean;
	    path: string;
	    version: string;
	
	    static createFrom(source: any = {}) {
	        return new GuidanceStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.stale = source["stale"];
	        this.path = source["path"];
	        this.version = source["version"];
	    }
	}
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
	    createdAt: string;
	    lastUsedAt?: string;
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
	        this.createdAt = source["createdAt"];
	        this.lastUsedAt = source["lastUsedAt"];
	        this.token = source["token"];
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
	export class ProxySettings {
	    mode: string;
	    type: string;
	    host?: string;
	    port?: number;
	    user?: string;
	    password?: string;
	    hasPassword: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProxySettings(source);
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
	export class SaveInstalledOpts {
	    server: string;
	    kind: string;
	    label: string;
	    field: string;
	    value: string;
	    notes?: string;
	    public?: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new SaveInstalledOpts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.server = source["server"];
	        this.kind = source["kind"];
	        this.label = source["label"];
	        this.field = source["field"];
	        this.value = source["value"];
	        this.notes = source["notes"];
	        this.public = source["public"];
	    }
	}
	export class Server {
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
	    proxy: ProxySettings;
	    password?: string;
	    keyPassphrase?: string;
	    hasPassword: boolean;
	    previousAlias?: string;
	
	    static createFrom(source: any = {}) {
	        return new Server(source);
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
	        this.proxy = this.convertValues(source["proxy"], ProxySettings);
	        this.password = source["password"];
	        this.keyPassphrase = source["keyPassphrase"];
	        this.hasPassword = source["hasPassword"];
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
	    outboundAllowlistDisabled: boolean;
	    outboundHosts: string[];
	    redactionTTLDays: number;
	    customDangerPatterns: string[];
	    proxy: ProxySettings;
	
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
	        this.outboundAllowlistDisabled = source["outboundAllowlistDisabled"];
	        this.outboundHosts = source["outboundHosts"];
	        this.redactionTTLDays = source["redactionTTLDays"];
	        this.customDangerPatterns = source["customDangerPatterns"];
	        this.proxy = this.convertValues(source["proxy"], ProxySettings);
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
	export class Token {
	    id: string;
	    name: string;
	    client: string;
	    servers: string[];
	    databases: string[];
	    cidrs: string[];
	    createdAt: string;
	    lastUsedAt?: string;
	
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
	        this.createdAt = source["createdAt"];
	        this.lastUsedAt = source["lastUsedAt"];
	    }
	}
	export class UpdateTokenOpts {
	    id: string;
	    name: string;
	    servers: string[];
	    databases: string[];
	    cidrs: string[];
	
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

