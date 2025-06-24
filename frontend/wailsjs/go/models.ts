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

