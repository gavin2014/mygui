export namespace dataintegrator {
	
	export class DatabaseConfig {
	    host: string;
	    port: string;
	    database: string;
	    user: string;
	    password?: string;
	
	    static createFrom(source: any = {}) {
	        return new DatabaseConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.host = source["host"];
	        this.port = source["port"];
	        this.database = source["database"];
	        this.user = source["user"];
	        this.password = source["password"];
	    }
	}
	export class DatabaseInfo {
	    name: string;
	    owner: string;
	    size: string;
	
	    static createFrom(source: any = {}) {
	        return new DatabaseInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.owner = source["owner"];
	        this.size = source["size"];
	    }
	}
	export class TableMapping {
	    sourceTable: string;
	    targetTable: string;
	    sourceFile: string;
	    selected: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TableMapping(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sourceTable = source["sourceTable"];
	        this.targetTable = source["targetTable"];
	        this.sourceFile = source["sourceFile"];
	        this.selected = source["selected"];
	    }
	}
	export class ImportConfig {
	    targetDatabase: string;
	    tableMappings: TableMapping[];
	    overwriteMode: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.targetDatabase = source["targetDatabase"];
	        this.tableMappings = this.convertValues(source["tableMappings"], TableMapping);
	        this.overwriteMode = source["overwriteMode"];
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
	export class ProcessConfig {
	    maxMemoryMB: number;
	    batchSize: number;
	    bufferSizeKB: number;
	    enableLargeFile: boolean;
	    maxFileSizeMB: number;
	    skipLargeFiles: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProcessConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.maxMemoryMB = source["maxMemoryMB"];
	        this.batchSize = source["batchSize"];
	        this.bufferSizeKB = source["bufferSizeKB"];
	        this.enableLargeFile = source["enableLargeFile"];
	        this.maxFileSizeMB = source["maxFileSizeMB"];
	        this.skipLargeFiles = source["skipLargeFiles"];
	    }
	}
	export class ProcessLog {
	    // Go type: time
	    timestamp: any;
	    message: string;
	    type: string;
	
	    static createFrom(source: any = {}) {
	        return new ProcessLog(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timestamp = this.convertValues(source["timestamp"], null);
	        this.message = source["message"];
	        this.type = source["type"];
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
	export class ProcessProgress {
	    stage: string;
	    progress: number;
	    currentFile: string;
	    message: string;
	    totalFiles: number;
	    processedFiles: number;
	
	    static createFrom(source: any = {}) {
	        return new ProcessProgress(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.stage = source["stage"];
	        this.progress = source["progress"];
	        this.currentFile = source["currentFile"];
	        this.message = source["message"];
	        this.totalFiles = source["totalFiles"];
	        this.processedFiles = source["processedFiles"];
	    }
	}
	export class ProcessStats {
	    totalRecords: number;
	    typeStats: Record<string, number>;
	    processTime: number;
	    filesCount: number;
	
	    static createFrom(source: any = {}) {
	        return new ProcessStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.totalRecords = source["totalRecords"];
	        this.typeStats = source["typeStats"];
	        this.processTime = source["processTime"];
	        this.filesCount = source["filesCount"];
	    }
	}
	export class ProcessTask {
	    id: string;
	    // Go type: time
	    startTime: any;
	    // Go type: time
	    endTime?: any;
	    status: string;
	    progress: ProcessProgress;
	    logs: ProcessLog[];
	    stats?: ProcessStats;
	    folderPath: string;
	    dbConfig: DatabaseConfig;
	    processedFiles: string[];
	    allFiles: string[];
	    currentFileIndex: number;
	    canResume: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProcessTask(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.startTime = this.convertValues(source["startTime"], null);
	        this.endTime = this.convertValues(source["endTime"], null);
	        this.status = source["status"];
	        this.progress = this.convertValues(source["progress"], ProcessProgress);
	        this.logs = this.convertValues(source["logs"], ProcessLog);
	        this.stats = this.convertValues(source["stats"], ProcessStats);
	        this.folderPath = source["folderPath"];
	        this.dbConfig = this.convertValues(source["dbConfig"], DatabaseConfig);
	        this.processedFiles = source["processedFiles"];
	        this.allFiles = source["allFiles"];
	        this.currentFileIndex = source["currentFileIndex"];
	        this.canResume = source["canResume"];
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
	export class TableInfo {
	    name: string;
	    fileName: string;
	    filePath: string;
	    hasData: boolean;
	    dataCount: number;
	
	    static createFrom(source: any = {}) {
	        return new TableInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.fileName = source["fileName"];
	        this.filePath = source["filePath"];
	        this.hasData = source["hasData"];
	        this.dataCount = source["dataCount"];
	    }
	}

}

export namespace gitlabanalyzer {
	
	export class GitLabConfig {
	    apiKey: string;
	    baseUrl: string;
	    whitelist: string[];
	
	    static createFrom(source: any = {}) {
	        return new GitLabConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.apiKey = source["apiKey"];
	        this.baseUrl = source["baseUrl"];
	        this.whitelist = source["whitelist"];
	    }
	}
	export class AnalyzeRequest {
	    config: GitLabConfig;
	    date: string;
	
	    static createFrom(source: any = {}) {
	        return new AnalyzeRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.config = this.convertValues(source["config"], GitLabConfig);
	        this.date = source["date"];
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
	export class CommitStats {
	    additions: number;
	    deletions: number;
	    total: number;
	
	    static createFrom(source: any = {}) {
	        return new CommitStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.additions = source["additions"];
	        this.deletions = source["deletions"];
	        this.total = source["total"];
	    }
	}
	export class CommitInfo {
	    id: string;
	    short_id: string;
	    title: string;
	    message: string;
	    author_name: string;
	    author_email: string;
	    // Go type: time
	    authored_date: any;
	    // Go type: time
	    committed_date: any;
	    web_url: string;
	    project_name: string;
	    project_id: number;
	    stats?: CommitStats;
	
	    static createFrom(source: any = {}) {
	        return new CommitInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.short_id = source["short_id"];
	        this.title = source["title"];
	        this.message = source["message"];
	        this.author_name = source["author_name"];
	        this.author_email = source["author_email"];
	        this.authored_date = this.convertValues(source["authored_date"], null);
	        this.committed_date = this.convertValues(source["committed_date"], null);
	        this.web_url = source["web_url"];
	        this.project_name = source["project_name"];
	        this.project_id = source["project_id"];
	        this.stats = this.convertValues(source["stats"], CommitStats);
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
	
	
	export class UserWorkSummary {
	    userId: number;
	    userName: string;
	    userEmail: string;
	    username: string;
	    commitCount: number;
	    projectCount: number;
	    commits: CommitInfo[];
	    analysis: string;
	    totalLines: number;
	    additions: number;
	    deletions: number;
	    hasWork: boolean;
	    projects: string[];
	
	    static createFrom(source: any = {}) {
	        return new UserWorkSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.userId = source["userId"];
	        this.userName = source["userName"];
	        this.userEmail = source["userEmail"];
	        this.username = source["username"];
	        this.commitCount = source["commitCount"];
	        this.projectCount = source["projectCount"];
	        this.commits = this.convertValues(source["commits"], CommitInfo);
	        this.analysis = source["analysis"];
	        this.totalLines = source["totalLines"];
	        this.additions = source["additions"];
	        this.deletions = source["deletions"];
	        this.hasWork = source["hasWork"];
	        this.projects = source["projects"];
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

export namespace setting {
	
	export class Common {
	    theme: string;
	    autoStart: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Common(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.theme = source["theme"];
	        this.autoStart = source["autoStart"];
	    }
	}
	export class SQLViewer {
	    defaultPath: string;
	    syntaxHighlight: boolean;
	    wordWrap: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SQLViewer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.defaultPath = source["defaultPath"];
	        this.syntaxHighlight = source["syntaxHighlight"];
	        this.wordWrap = source["wordWrap"];
	    }
	}
	export class Translator {
	    apiEndpoint: string;
	    apiKey: string;
	    model: string;
	    httpProxy: string;
	    shortcutKey: string;
	    enableMiddleMouse: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Translator(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.apiEndpoint = source["apiEndpoint"];
	        this.apiKey = source["apiKey"];
	        this.model = source["model"];
	        this.httpProxy = source["httpProxy"];
	        this.shortcutKey = source["shortcutKey"];
	        this.enableMiddleMouse = source["enableMiddleMouse"];
	    }
	}
	export class Settings {
	    Common: Common;
	    Translator: Translator;
	    SQLViewer: SQLViewer;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Common = this.convertValues(source["Common"], Common);
	        this.Translator = this.convertValues(source["Translator"], Translator);
	        this.SQLViewer = this.convertValues(source["SQLViewer"], SQLViewer);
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

