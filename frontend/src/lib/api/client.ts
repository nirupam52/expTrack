import { z, type ZodType } from 'zod';

const errorResponseSchema = z.object({
	message: z.string().optional(),
	error: z.string().optional(),
	detail: z.string().optional()
});
const csrfSchema = z.object({ token: z.string().min(1) });

export class HttpError extends Error {
	constructor(public readonly status: number, public readonly detail?: string) {
		super(detail ?? `Request failed with status ${status}`);
		this.name = 'HttpError';
	}
}

export class MutationUnconfirmedError extends Error {
	constructor(cause: unknown) {
		super('Could not confirm the mutation', { cause });
	}
}

async function responseError(response: Response) {
	const body: unknown = response.headers.get('content-type')?.includes('json')
		? await response.json().catch(() => null)
		: null;
	const parsed = errorResponseSchema.safeParse(body);
	const candidate = parsed.success
		? parsed.data.message ?? parsed.data.error ?? parsed.data.detail
		: undefined;
	const detail = candidate && candidate.length <= 200 && !/[<>]/.test(candidate) ? candidate : undefined;
	return new HttpError(response.status, detail);
}

async function parseJson<T>(response: Response, schema: ZodType<T>) {
	const body: unknown = await response.json();
	return schema.parse(body);
}

type AccountScope = { email: string; onEnded: () => void };
let accountScope: AccountScope | undefined;

export function bindRequestAccount(scope?: AccountScope) {
	accountScope = scope;
}

async function request(path: string, scope: AccountScope | undefined, init?: RequestInit) {
	const headers = new Headers(init?.headers);
	if (scope) headers.set('X-ExpTrack-Account', scope.email);
	const response = await fetch(path, { credentials: 'same-origin', ...init, headers });
	if (response.status === 401 && scope && scope === accountScope) {
		accountScope = undefined;
		scope.onEnded();
	}
	return response;
}

async function fetchJson<T>(path: string, schema: ZodType<T>, scope = accountScope): Promise<T> {
	const response = await request(path, scope);
	if (!response.ok) throw await responseError(response);
	return parseJson(response, schema);
}

function requestBody(body: unknown, contentType: string): BodyInit {
	if (contentType === 'application/json') return JSON.stringify(body);
	if (body instanceof URLSearchParams) return body;
	throw new TypeError(`Unsupported request content type: ${contentType}`);
}

async function csrfToken(scope: AccountScope | undefined) {
	return (await fetchJson('/api/auth/csrf', csrfSchema, scope)).token;
}

export function get<T>(path: string, schema: ZodType<T>) {
	return fetchJson(path, schema);
}

export function post<T>(path: string, body: unknown, responseSchema: ZodType<T>, contentType?: string): Promise<T>;
export function post(path: string, body: unknown, contentType?: string): Promise<void>;
export function post<T>(
	path: string,
	body: unknown,
	responseSchemaOrContentType?: ZodType<T> | string,
	requestedContentType = 'application/json'
): Promise<T | void> {
	const responseSchema = typeof responseSchemaOrContentType === 'string' ? undefined : responseSchemaOrContentType;
	const contentType = typeof responseSchemaOrContentType === 'string' ? responseSchemaOrContentType : requestedContentType;
	return mutate('POST', path, body, responseSchema, contentType);
}

export function put<T>(path: string, body: unknown, responseSchema: ZodType<T>): Promise<T> {
	return mutate('PUT', path, body, responseSchema) as Promise<T>;
}

export async function del(path: string): Promise<'deleted' | 'absent'> {
	const response = await sendMutation('DELETE', path);
	if (response.status === 204) return 'deleted';
	if (response.status === 404) return 'absent';
	if (!response.ok) throw await mutationError(response);
	throw new MutationUnconfirmedError(new Error(`Unexpected DELETE status ${response.status}`));
}

async function mutationError(response: Response) {
	const cause = await responseError(response);
	return response.status < 500 && response.status !== 408 ? cause : new MutationUnconfirmedError(cause);
}

async function sendMutation(method: 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown, contentType = 'application/json') {
	const scope = accountScope;
	const headers: Record<string, string> = { 'X-CSRF-TOKEN': await csrfToken(scope) };
	if (scope !== accountScope) throw new HttpError(401);
	if (body !== undefined) headers['Content-Type'] = contentType;
	const encoded = body === undefined ? undefined : requestBody(body, contentType);
	try {
		return await request(path, scope, { method, headers, body: encoded });
	} catch (cause) {
		throw new MutationUnconfirmedError(cause);
	}
}

async function mutate<T>(
	method: 'POST' | 'PUT',
	path: string,
	body?: unknown,
	responseSchema?: ZodType<T>,
	contentType?: string
): Promise<T | void> {
	const response = await sendMutation(method, path, body, contentType);
	if (!response.ok) throw await mutationError(response);
	if (!responseSchema) return;
	try {
		return await parseJson(response, responseSchema);
	} catch (cause) {
		throw new MutationUnconfirmedError(cause);
	}
}
