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

export async function get<T>(path: string, schema: ZodType<T>): Promise<T> {
	const response = await request(path, accountScope);
	if (!response.ok) throw await responseError(response);
	return parseJson(response, schema);
}

export function post<T>(path: string, body: unknown, responseSchema: ZodType<T>): Promise<T>;
export function post(path: string, body: unknown): Promise<void>;
export function post<T>(path: string, body: unknown, responseSchema?: ZodType<T>): Promise<T | void> {
	return mutate('POST', path, body, responseSchema);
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

async function sendMutation(method: 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown) {
	const scope = accountScope;
	const { token } = await get('/api/auth/csrf', csrfSchema);
	if (scope !== accountScope) throw new HttpError(401);
	const headers: Record<string, string> = { 'X-CSRF-TOKEN': token };
	let encoded: BodyInit | undefined;
	if (body instanceof URLSearchParams) {
		headers['Content-Type'] = 'application/x-www-form-urlencoded';
		encoded = body;
	} else if (body !== undefined) {
		headers['Content-Type'] = 'application/json';
		encoded = JSON.stringify(body);
	}
	try {
		return await request(path, scope, { method, headers, body: encoded });
	} catch (cause) {
		throw new MutationUnconfirmedError(cause);
	}
}

async function mutate<T>(
	method: 'POST' | 'PUT',
	path: string,
	body: unknown,
	responseSchema?: ZodType<T>
): Promise<T | void> {
	const response = await sendMutation(method, path, body);
	if (!response.ok) throw await mutationError(response);
	if (!responseSchema) return;
	try {
		return await parseJson(response, responseSchema);
	} catch (cause) {
		throw new MutationUnconfirmedError(cause);
	}
}
