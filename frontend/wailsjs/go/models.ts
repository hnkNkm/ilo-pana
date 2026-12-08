export namespace assertion {
	
	export class KindInfo {
	    kind: string;
	    usesTarget: boolean;
	    usesExpected: boolean;
	    description: string;
	
	    static createFrom(source: any = {}) {
	        return new KindInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.usesTarget = source["usesTarget"];
	        this.usesExpected = source["usesExpected"];
	        this.description = source["description"];
	    }
	}
	export class Rule {
	    name: string;
	    kind: string;
	    target?: string;
	    expected?: string;
	
	    static createFrom(source: any = {}) {
	        return new Rule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.target = source["target"];
	        this.expected = source["expected"];
	    }
	}
	export class Result {
	    rule: Rule;
	    passed: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rule = this.convertValues(source["rule"], Rule);
	        this.passed = source["passed"];
	        this.message = source["message"];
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

export namespace capture {
	
	export class Result {
	    variable: string;
	    ok: boolean;
	    value: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.variable = source["variable"];
	        this.ok = source["ok"];
	        this.value = source["value"];
	        this.message = source["message"];
	    }
	}
	export class Rule {
	    variable: string;
	    source: string;
	    expression?: string;
	
	    static createFrom(source: any = {}) {
	        return new Rule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.variable = source["variable"];
	        this.source = source["source"];
	        this.expression = source["expression"];
	    }
	}
	export class SourceInfo {
	    source: string;
	    label: string;
	    usesExpression: boolean;
	    expressionHint: string;
	    description: string;
	    cliName: string;
	
	    static createFrom(source: any = {}) {
	        return new SourceInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.label = source["label"];
	        this.usesExpression = source["usesExpression"];
	        this.expressionHint = source["expressionHint"];
	        this.description = source["description"];
	        this.cliName = source["cliName"];
	    }
	}

}

export namespace collection {
	
	export class SavedAuth {
	    type: string;
	    username?: string;
	
	    static createFrom(source: any = {}) {
	        return new SavedAuth(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.username = source["username"];
	    }
	}
	export class SavedAssertion {
	    name?: string;
	    kind: string;
	    target?: string;
	    expected?: string;
	
	    static createFrom(source: any = {}) {
	        return new SavedAssertion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.target = source["target"];
	        this.expected = source["expected"];
	    }
	}
	export class SavedFormField {
	    key: string;
	    value?: string;
	    type?: string;
	    fileName?: string;
	    contentType?: string;
	
	    static createFrom(source: any = {}) {
	        return new SavedFormField(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.value = source["value"];
	        this.type = source["type"];
	        this.fileName = source["fileName"];
	        this.contentType = source["contentType"];
	    }
	}
	export class SavedRequest {
	    name: string;
	    method: string;
	    url: string;
	    headers?: Record<string, string>;
	    body?: string;
	    variables?: Record<string, string>;
	    disabledHeaders?: Record<string, string>;
	    disabledVariables?: Record<string, string>;
	    bodyFormat?: string;
	    formFields?: SavedFormField[];
	    timeoutSec?: number;
	    sessionName?: string;
	    environment?: string;
	    assertions?: SavedAssertion[];
	    auth?: SavedAuth;
	    captures?: capture.Rule[];
	    insecure?: boolean;
	    noFollow?: boolean;
	    maxRedirects?: number;
	    // Go type: time
	    created: any;
	    // Go type: time
	    updated: any;
	
	    static createFrom(source: any = {}) {
	        return new SavedRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.method = source["method"];
	        this.url = source["url"];
	        this.headers = source["headers"];
	        this.body = source["body"];
	        this.variables = source["variables"];
	        this.disabledHeaders = source["disabledHeaders"];
	        this.disabledVariables = source["disabledVariables"];
	        this.bodyFormat = source["bodyFormat"];
	        this.formFields = this.convertValues(source["formFields"], SavedFormField);
	        this.timeoutSec = source["timeoutSec"];
	        this.sessionName = source["sessionName"];
	        this.environment = source["environment"];
	        this.assertions = this.convertValues(source["assertions"], SavedAssertion);
	        this.auth = this.convertValues(source["auth"], SavedAuth);
	        this.captures = this.convertValues(source["captures"], capture.Rule);
	        this.insecure = source["insecure"];
	        this.noFollow = source["noFollow"];
	        this.maxRedirects = source["maxRedirects"];
	        this.created = this.convertValues(source["created"], null);
	        this.updated = this.convertValues(source["updated"], null);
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
	export class Collection {
	    name: string;
	    requests: SavedRequest[];
	    // Go type: time
	    created: any;
	    // Go type: time
	    updated: any;
	
	    static createFrom(source: any = {}) {
	        return new Collection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.requests = this.convertValues(source["requests"], SavedRequest);
	        this.created = this.convertValues(source["created"], null);
	        this.updated = this.convertValues(source["updated"], null);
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

export namespace config {
	
	export class FormField {
	    key: string;
	    value: string;
	    isFile: boolean;
	    fileName: string;
	    fileContent: number[];
	    contentType: string;
	
	    static createFrom(source: any = {}) {
	        return new FormField(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.value = source["value"];
	        this.isFile = source["isFile"];
	        this.fileName = source["fileName"];
	        this.fileContent = source["fileContent"];
	        this.contentType = source["contentType"];
	    }
	}

}

export namespace curl {
	
	export class Request {
	    method: string;
	    url: string;
	    headers?: Record<string, string>;
	    body?: string;
	    bodyFormat?: string;
	    formFields?: config.FormField[];
	    warnings?: string[];
	
	    static createFrom(source: any = {}) {
	        return new Request(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.method = source["method"];
	        this.url = source["url"];
	        this.headers = source["headers"];
	        this.body = source["body"];
	        this.bodyFormat = source["bodyFormat"];
	        this.formFields = this.convertValues(source["formFields"], config.FormField);
	        this.warnings = source["warnings"];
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

export namespace environment {
	
	export class Environment {
	    name: string;
	    variables: Record<string, string>;
	    // Go type: time
	    created: any;
	    // Go type: time
	    updated: any;
	
	    static createFrom(source: any = {}) {
	        return new Environment(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.variables = source["variables"];
	        this.created = this.convertValues(source["created"], null);
	        this.updated = this.convertValues(source["updated"], null);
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

export namespace main {
	
	export class ImportedFile {
	    name: string;
	    content: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportedFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.content = source["content"];
	    }
	}

}

export namespace response {
	
	export class Cookie {
	    name: string;
	    value: string;
	    domain: string;
	    path: string;
	    expires: string;
	    maxAge: number;
	    secure: boolean;
	    httpOnly: boolean;
	    sameSite: string;
	    raw: string;
	
	    static createFrom(source: any = {}) {
	        return new Cookie(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.value = source["value"];
	        this.domain = source["domain"];
	        this.path = source["path"];
	        this.expires = source["expires"];
	        this.maxAge = source["maxAge"];
	        this.secure = source["secure"];
	        this.httpOnly = source["httpOnly"];
	        this.sameSite = source["sameSite"];
	        this.raw = source["raw"];
	    }
	}
	export class Header {
	    name: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new Header(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.value = source["value"];
	    }
	}
	export class Hop {
	    method: string;
	    url: string;
	    statusCode: number;
	
	    static createFrom(source: any = {}) {
	        return new Hop(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.method = source["method"];
	        this.url = source["url"];
	        this.statusCode = source["statusCode"];
	    }
	}
	export class SentRequest {
	    method: string;
	    url: string;
	    headers: Header[];
	    bodySize: number;
	    body: string;
	    bodyIsBinary: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SentRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.method = source["method"];
	        this.url = source["url"];
	        this.headers = this.convertValues(source["headers"], Header);
	        this.bodySize = source["bodySize"];
	        this.body = source["body"];
	        this.bodyIsBinary = source["bodyIsBinary"];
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
	export class Timing {
	    dnsMs: number;
	    connectMs: number;
	    tlsMs: number;
	    firstByteMs: number;
	    downloadMs: number;
	    totalMs: number;
	
	    static createFrom(source: any = {}) {
	        return new Timing(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dnsMs = source["dnsMs"];
	        this.connectMs = source["connectMs"];
	        this.tlsMs = source["tlsMs"];
	        this.firstByteMs = source["firstByteMs"];
	        this.downloadMs = source["downloadMs"];
	        this.totalMs = source["totalMs"];
	    }
	}
	export class ResponseData {
	    statusCode: number;
	    status: string;
	    proto: string;
	    url: string;
	    headers: Header[];
	    contentType: string;
	    sizeBytes: number;
	    truncated: boolean;
	    body: string;
	    bodyBase64?: string;
	    isBinary: boolean;
	    elapsedMs: number;
	    warning?: string;
	    timing: Timing;
	    request: SentRequest;
	    redirects: Hop[];
	    cookies: Cookie[];
	
	    static createFrom(source: any = {}) {
	        return new ResponseData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.statusCode = source["statusCode"];
	        this.status = source["status"];
	        this.proto = source["proto"];
	        this.url = source["url"];
	        this.headers = this.convertValues(source["headers"], Header);
	        this.contentType = source["contentType"];
	        this.sizeBytes = source["sizeBytes"];
	        this.truncated = source["truncated"];
	        this.body = source["body"];
	        this.bodyBase64 = source["bodyBase64"];
	        this.isBinary = source["isBinary"];
	        this.elapsedMs = source["elapsedMs"];
	        this.warning = source["warning"];
	        this.timing = this.convertValues(source["timing"], Timing);
	        this.request = this.convertValues(source["request"], SentRequest);
	        this.redirects = this.convertValues(source["redirects"], Hop);
	        this.cookies = this.convertValues(source["cookies"], Cookie);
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

export namespace sensitive {
	
	export class Rules {
	    exact: string[];
	    suffixes: string[];
	
	    static createFrom(source: any = {}) {
	        return new Rules(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.exact = source["exact"];
	        this.suffixes = source["suffixes"];
	    }
	}

}

export namespace service {
	
	export class CurlParams {
	    method: string;
	    url: string;
	    headers: Record<string, string>;
	    body: string;
	    bodyFormat: string;
	    formFields: config.FormField[];
	    environment: string;
	    variables: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new CurlParams(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.method = source["method"];
	        this.url = source["url"];
	        this.headers = source["headers"];
	        this.body = source["body"];
	        this.bodyFormat = source["bodyFormat"];
	        this.formFields = this.convertValues(source["formFields"], config.FormField);
	        this.environment = source["environment"];
	        this.variables = source["variables"];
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
	export class ExecuteResult {
	    response?: response.ResponseData;
	    assertions: assertion.Result[];
	    captures: capture.Result[];
	
	    static createFrom(source: any = {}) {
	        return new ExecuteResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.response = this.convertValues(source["response"], response.ResponseData);
	        this.assertions = this.convertValues(source["assertions"], assertion.Result);
	        this.captures = this.convertValues(source["captures"], capture.Result);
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
	export class RequestParams {
	    method: string;
	    url: string;
	    body: string;
	    bodyFormat: string;
	    formFields: config.FormField[];
	    headers: Record<string, string>;
	    timeoutMs: number;
	    sessionName: string;
	    sessionNew: boolean;
	    variables: Record<string, string>;
	    environment: string;
	    requestId: string;
	    assertions: assertion.Rule[];
	    captures: capture.Rule[];
	    insecure: boolean;
	    noFollow: boolean;
	    maxRedirects: number;
	
	    static createFrom(source: any = {}) {
	        return new RequestParams(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.method = source["method"];
	        this.url = source["url"];
	        this.body = source["body"];
	        this.bodyFormat = source["bodyFormat"];
	        this.formFields = this.convertValues(source["formFields"], config.FormField);
	        this.headers = source["headers"];
	        this.timeoutMs = source["timeoutMs"];
	        this.sessionName = source["sessionName"];
	        this.sessionNew = source["sessionNew"];
	        this.variables = source["variables"];
	        this.environment = source["environment"];
	        this.requestId = source["requestId"];
	        this.assertions = this.convertValues(source["assertions"], assertion.Rule);
	        this.captures = this.convertValues(source["captures"], capture.Rule);
	        this.insecure = source["insecure"];
	        this.noFollow = source["noFollow"];
	        this.maxRedirects = source["maxRedirects"];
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

