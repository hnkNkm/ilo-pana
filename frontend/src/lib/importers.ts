// Collection save and import flows. Each function performs the backend call
// and returns the user-facing success message (or the imported draft); errors
// are thrown for the caller to surface.

import { importCollection, importCurl, importOpenAPI, newSavedRequest, saveRequest } from './app-client';
import { fromSavedRequest, toSavedRequest, type RequestDraft } from './request-draft';

/** Saves a draft as a named request in a collection (created on demand). */
export async function saveDraftToCollection(collectionName: string, requestName: string, draft: RequestDraft): Promise<string> {
	const collection = collectionName.trim();
	const name = requestName.trim();
	if (!collection) throw new Error('Enter a collection name to save this request.');
	if (!name) throw new Error('Enter a request name to save this request.');
	await saveRequest(collection, newSavedRequest(toSavedRequest(name, draft)));
	return `Saved "${name}" to "${collection}".`;
}

/** Imports a collection exported by ilo-pana (JSON). */
export async function importCollectionJson(json: string): Promise<string> {
	await importCollection(json);
	return 'Collection imported from clipboard.';
}

/** Parses a curl command into a draft. */
export async function importCurlCommand(command: string): Promise<{ draft: RequestDraft; message: string }> {
	const req = await importCurl(command);
	return { draft: fromSavedRequest(req), message: `Imported ${req.method} ${req.url} from cURL.` };
}

/** Imports the endpoints of an OpenAPI/Swagger document into a collection. */
export async function importOpenApiDocument(content: string, collectionName: string): Promise<string> {
	const target = collectionName.trim();
	const n = await importOpenAPI(content, target);
	return target ? `Imported ${n} endpoints into "${target}".` : `Imported ${n} endpoints.`;
}
