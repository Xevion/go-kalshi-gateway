export interface Market {
	ticker: string;
	event_ticker: string;
	title: string;
	subtitle: string;
	open_time: string;
	close_time: string;
	expiration_time: string;
	status: string;
	yes_bid: number;
	yes_ask: number;
	no_bid: number;
	no_ask: number;
	last_price: number;
	previous_price: number;
	volume: number;
	volume_24h: number;
	liquidity: number;
	open_interest: number;
}

export interface OrderbookLevel {
	price: number;
	quantity: number;
}

export interface Orderbook {
	yes: OrderbookLevel[];
	no: OrderbookLevel[];
}

export interface Trade {
	trade_id: string;
	ticker: string;
	count: number;
	yes_price: number;
	no_price: number;
	taker_side: string;
	created_time: string;
}

export interface RichMarket {
	market: Market;
	orderbook?: Orderbook;
	recent_trades?: Trade[];
	fetched_at: string;
}

export interface Series {
	ticker: string;
	title: string;
	category: string;
	frequency?: string;
	tags?: string[];
}

export interface Event {
	event_ticker: string;
	series_ticker: string;
	title: string;
	sub_title?: string;
	category: string;
	mutually_exclusive: boolean;
	markets?: Market[];
}

export interface EventOverview {
	event: Event;
	market_count: number;
	total_volume: number;
	volume_24h: number;
	total_liquidity: number;
	total_open_interest: number;
	status_counts: Record<string, number>;
	fetched_at: string;
}

export interface DayHours {
	open_time: string;
	close_time: string;
}

export interface StandardHours {
	start_time: string;
	end_time: string;
	monday?: DayHours[];
	tuesday?: DayHours[];
	wednesday?: DayHours[];
	thursday?: DayHours[];
	friday?: DayHours[];
	saturday?: DayHours[];
	sunday?: DayHours[];
}

export interface MaintenanceWindow {
	start_datetime: string;
	end_datetime: string;
}

export interface Schedule {
	standard_hours?: StandardHours[];
	maintenance_windows?: MaintenanceWindow[];
}

export interface ExchangeStatus {
	exchange_active: boolean;
	trading_active: boolean;
	schedule?: Schedule;
	fetched_at: string;
}

export type CategoriesTags = Record<string, string[]>;

export interface ApiError {
	error: string;
}

export interface MarketsResponse {
	markets: Market[];
	cursor: string;
}

export interface SeriesResponse {
	series: Series[];
	cursor: string;
}

export interface CategoriesResponse {
	categories: CategoriesTags;
}
