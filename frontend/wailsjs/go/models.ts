export namespace setting {
	
	export class Settings {
	    // Go type: struct { Theme string "json:\"theme\""; AutoStart bool "json:\"autoStart\""; ShortcutKey string "json:\"shortcutKey\"" }
	    Common: any;
	    // Go type: struct { APIEndpoint string "json:\"apiEndpoint\""; APIKey string "json:\"apiKey\""; Model string "json:\"model\""; HTTPProxy string "json:\"httpProxy\"" }
	    Translator: any;
	    // Go type: struct { DefaultPath string "json:\"defaultPath\""; SyntaxHighlight bool "json:\"syntaxHighlight\""; WordWrap bool "json:\"wordWrap\"" }
	    SQLViewer: any;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Common = this.convertValues(source["Common"], Object);
	        this.Translator = this.convertValues(source["Translator"], Object);
	        this.SQLViewer = this.convertValues(source["SQLViewer"], Object);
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

