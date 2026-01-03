import { browser } from '$app/environment';
import type {
	RichMarket,
	ExchangeStatus,
	MarketsResponse,
	SeriesResponse,
	CategoriesResponse,
	EventOverview
} from './types';

const API_KEY_STORAGE_KEY = 'kalshi_gateway_api_key';

function getApiBase(): string {
	// In production (static build), API is on same origin
	// In development, connect directly to Go backend
	if (browser && import.meta.env.DEV) {
		return 'http://localhost:8080';
	}
	return '';
}

export function getApiKey(): string | null {
	if (typeof window === 'undefined') return null;
	return localStorage.getItem(API_KEY_STORAGE_KEY);
}

export function setApiKey(key: string): void {
	if (typeof window === 'undefined') return;
	localStorage.setItem(API_KEY_STORAGE_KEY, key);
}

export function clearApiKey(): void {
	if (typeof window === 'undefined') return;
	localStorage.removeItem(API_KEY_STORAGE_KEY);
}

export class ApiClientError extends Error {
	constructor(
		message: string,
		public status: number
	) {
		super(message);
		this.name = 'ApiClientError';
	}
}

async function apiFetch<T>(path: string, options?: RequestInit): Promise<T> {
	const key = getApiKey();
	const headers: Record<string, string> = {
		'Content-Type': 'application/json',
		...(options?.headers as Record<string, string>)
	};

	if (key) {
		headers['Authorization'] = `Bearer ${key}`;
	}

	const url = `${getApiBase()}${path}`;
	const response = await fetch(url, {
		...options,
		headers
	});

	if (!response.ok) {
		let message = `Request failed: ${response.status}`;
		try {
			const data = await response.json();
			if (data.error) message = data.error;
		} catch {
			// ignore parse errors
		}
		throw new ApiClientError(message, response.status);
	}

	return response.json();
}

export async function getExchangeStatus(): Promise<ExchangeStatus> {
	return apiFetch<ExchangeStatus>('/v1/exchange/status');
}

export async function getCategories(): Promise<CategoriesResponse> {
	return apiFetch<CategoriesResponse>('/v1/categories');
}

export interface MarketListParams {
	status?: string;
	event_ticker?: string;
	series_ticker?: string;
	cursor?: string;
	limit?: number;
}

export async function getMarkets(params?: MarketListParams): Promise<MarketsResponse> {
	const searchParams = new URLSearchParams();
	if (params?.status) searchParams.set('status', params.status);
	if (params?.event_ticker) searchParams.set('event_ticker', params.event_ticker);
	if (params?.series_ticker) searchParams.set('series_ticker', params.series_ticker);
	if (params?.cursor) searchParams.set('cursor', params.cursor);
	if (params?.limit) searchParams.set('limit', params.limit.toString());

	const query = searchParams.toString();
	const path = query ? `/v1/markets?${query}` : '/v1/markets';
	return apiFetch<MarketsResponse>(path);
}

export async function getMarket(ticker: string): Promise<RichMarket> {
	return apiFetch<RichMarket>(`/v1/markets/${encodeURIComponent(ticker)}`);
}

export async function getEventOverview(eventTicker: string): Promise<EventOverview> {
	return apiFetch<EventOverview>(`/v1/events/${encodeURIComponent(eventTicker)}/overview`);
}

export async function getSeriesByCategory(
	category: string,
	cursor?: string,
	limit?: number
): Promise<SeriesResponse> {
	const searchParams = new URLSearchParams();
	if (cursor) searchParams.set('cursor', cursor);
	if (limit) searchParams.set('limit', limit.toString());

	const query = searchParams.toString();
	const path = query
		? `/v1/categories/${encodeURIComponent(category)}/series?${query}`
		: `/v1/categories/${encodeURIComponent(category)}/series`;
	return apiFetch<SeriesResponse>(path);
}
