-- Hishumi canonical schema baseline (clean build from zero).
--
-- This is the single source of truth for building the current Hishumi schema
-- on an empty PostgreSQL database. It includes the canonical outbox envelope,
-- consumer inbox, AuditPort storage, and Terms acceptance schema directly.
-- There are no legacy tables, backfills, compatibility migrations, or data
-- repair steps. Forward-only feature migrations continue after version 1.

CREATE EXTENSION IF NOT EXISTS btree_gist WITH SCHEMA public;
COMMENT ON EXTENSION btree_gist IS 'support for indexing common datatypes in GiST';
CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;
COMMENT ON EXTENSION pg_trgm IS 'text similarity measurement and index searching based on trigrams';
CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public;
COMMENT ON EXTENSION pgcrypto IS 'cryptographic functions';
CREATE EXTENSION IF NOT EXISTS "uuid-ossp" WITH SCHEMA public;
COMMENT ON EXTENSION "uuid-ossp" IS 'generate universally unique identifiers (UUIDs)';
CREATE TYPE public.auction_status_enum AS ENUM (
    'scheduled',
    'active',
    'waiting_settlement',
    'ended',
    'cancelled',
    'lapsed'
);
CREATE TYPE public.bank_account_status_enum AS ENUM (
    'pending_review',
    'approved',
    'rejected',
    'deleted'
);
CREATE TYPE public.billing_status_enum AS ENUM (
    'pending',
    'paid',
    'failed'
);
CREATE TYPE public.billing_type_enum AS ENUM (
    'promotion_contract_funding'
);
CREATE TYPE public.case_status_enum AS ENUM (
    'open',
    'resolved'
);
CREATE TYPE public.chat_media_asset_status_enum AS ENUM (
    'pending',
    'finalized',
    'deleted'
);
CREATE TYPE public.chat_media_asset_type_enum AS ENUM (
    'image',
    'video'
);
CREATE TYPE public.chat_message_type_enum AS ENUM (
    'text',
    'negotiation_proposal',
    'system',
    'shipping_quote'
);
CREATE TYPE public.chat_resource_occurrence_operation_enum AS ENUM (
    'share_to_chat',
    'direct_commerce_insert_chat'
);
CREATE TYPE public.chat_room_type_enum AS ENUM (
    'direct',
    'negotiation',
    'support'
);
CREATE TYPE public.comment_media_type_enum AS ENUM (
    'image',
    'video'
);
CREATE TYPE public.comment_target_type_enum AS ENUM (
    'post'
);
CREATE TYPE public.decision_outcome_enum AS ENUM (
    'no_violation',
    'violation'
);
CREATE TYPE public.discount_applies_to_enum AS ENUM (
    'for_sale',
    'auction',
    'both'
);
CREATE TYPE public.discount_type_enum AS ENUM (
    'percentage',
    'flat_amount'
);
CREATE TYPE public.document_type_enum AS ENUM (
    'identity_ktp',
    'identity_selfie'
);
CREATE TYPE public.enforcement_status_enum AS ENUM (
    'pending',
    'processing',
    'succeeded',
    'failed',
    'deferred'
);
CREATE TYPE public.escrow_status_enum AS ENUM (
    'none',
    'holding',
    'released',
    'refunded'
);
CREATE TYPE public.for_sale_status_enum AS ENUM (
    'active',
    'sold',
    'withdrawn',
    'deferred'
);
CREATE TYPE public.ledger_entry_type_enum AS ENUM (
    'debit',
    'credit'
);
CREATE TYPE public.media_type_enum AS ENUM (
    'image',
    'video'
);
CREATE TYPE public.moderation_target_type_enum AS ENUM (
    'post',
    'comment',
    'for_sale',
    'auction',
    'user'
);
CREATE TYPE public.negotiation_resource_enum AS ENUM (
    'for_sale',
    'auction'
);
CREATE TYPE public.negotiation_status_enum AS ENUM (
    'active',
    'accepted',
    'cancelled',
    'expired'
);
CREATE TYPE public.notification_actor_kind_enum AS ENUM (
    'user',
    'system',
    'anonymized'
);
CREATE TYPE public.notification_audience_enum AS ENUM (
    'personal',
    'admin_work',
    'admin_alert'
);
CREATE TYPE public.order_source_enum AS ENUM (
    'for_sale',
    'auction',
    'negotiation'
);
CREATE TYPE public.order_status_enum AS ENUM (
    'pending_payment',
    'paid',
    'shipped',
    'completed',
    'cancelled',
    'cancelled_timeout',
    'expired',
    'refunded',
    'partially_refunded'
);
CREATE TYPE public.outbox_status_enum AS ENUM (
    'pending',
    'processing',
    'succeeded',
    'failed',
    'dead_letter'
);
CREATE TYPE public.payment_status_enum AS ENUM (
    'pending',
    'settlement',
    'capture',
    'deny',
    'cancel',
    'expire',
    'challenge'
);
CREATE TYPE public.payment_webhook_status_enum AS ENUM (
    'pending',
    'processing',
    'succeeded',
    'failed',
    'orphaned',
    'manual_review',
    'quarantined',
    'terminal_review',
    'captured_after_expiry'
);
CREATE TYPE public.post_resource_occurrence_operation_enum AS ENUM (
    'share_to_feed',
    'direct_commerce_insert_post'
);
CREATE TYPE public.post_status_enum AS ENUM (
    'active',
    'fulfilled',
    'deleted'
);
CREATE TYPE public.post_visibility_enum AS ENUM (
    'public',
    'followers_only',
    'private'
);
CREATE TYPE public.preparation_time_enum AS ENUM (
    '1_3_days',
    '4_7_days',
    '8_15_days'
);
CREATE TYPE public.promotion_contract_kind_enum AS ENUM (
    'internal',
    'external'
);
CREATE TYPE public.promotion_contract_status_enum AS ENUM (
    'pending_review',
    'prepared',
    'active',
    'paused',
    'finalizing',
    'rejected',
    'finalized'
);
CREATE TYPE public.promotion_target_type_enum AS ENUM (
    'for_sale',
    'auction',
    'external_product',
    'external_creative'
);
CREATE TYPE public.promotion_ticket_status_enum AS ENUM (
    'issued',
    'consumed',
    'invalidated'
);
CREATE TYPE public.refund_reason_enum AS ENUM (
    'item_not_received',
    'item_not_as_described',
    'item_damaged',
    'defective_item',
    'wrong_item',
    'change_of_mind',
    'delivery_delay',
    'other',
    'gateway_captured_after_order_invalid'
);
CREATE TYPE public.refund_status_enum AS ENUM (
    'pending_seller_review',
    'seller_approved',
    'seller_rejected',
    'escalated_to_admin',
    'admin_refunded',
    'admin_released',
    'system_refunded'
);
CREATE TYPE public.report_reason_code_enum AS ENUM (
    'scam_or_fraud',
    'prohibited_content',
    'harassment_or_abuse',
    'impersonation',
    'misleading_information',
    'commerce_violation',
    'other'
);
CREATE TYPE public.sale_surface_type_enum AS ENUM (
    'for_sale',
    'auction',
    'negotiation'
);
CREATE TYPE public.seller_tier_enum AS ENUM (
    'basic',
    'pro',
    'elite'
);
CREATE TYPE public.seller_verification_status_enum AS ENUM (
    'not_submitted',
    'pending_review',
    'needs_resubmission',
    'approved',
    'rejected',
    'suspended',
    'revoked',
    'under_investigation'
);
CREATE TYPE public.shipping_quote_status_enum AS ENUM (
    'ACTIVE',
    'USED',
    'EXPIRED',
    'INVALID'
);
CREATE TYPE public.shipping_transport_type_enum AS ENUM (
    'train',
    'bus',
    'travel',
    'plane',
    'custom'
);
CREATE TYPE public.subscription_status_enum AS ENUM (
    'inactive',
    'active',
    'expired'
);
CREATE TYPE public.ticket_category_enum AS ENUM (
    'order_issue',
    'payment_issue',
    'account_issue',
    'product_issue',
    'shipping_issue',
    'refund_request',
    'dispute',
    'technical_issue',
    'other'
);
CREATE TYPE public.ticket_escalation_enum AS ENUM (
    'none',
    'dispute',
    'finance',
    'ops'
);
CREATE TYPE public.ticket_priority_enum AS ENUM (
    'low',
    'medium',
    'high',
    'urgent'
);
CREATE TYPE public.ticket_status_enum AS ENUM (
    'open',
    'in_progress',
    'resolved',
    'closed',
    'waiting_user'
);
CREATE TYPE public.user_account_status_enum AS ENUM (
    'active',
    'suspended',
    'banned'
);
CREATE TYPE public.withdrawal_status_enum AS ENUM (
    'REQUESTED',
    'PROCESSING',
    'SUBMITTED',
    'SETTLING',
    'SETTLED',
    'FAILED_RETRYABLE',
    'FAILED_FINAL',
    'PILOT_BLOCKED',
    'COMPLETED',
    'FAILED',
    'SUBMISSION_UNCERTAIN',
    'AWAITING_APPROVAL'
);
CREATE FUNCTION public.auctions_bump_search_rev() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.search_rev := OLD.search_rev + 1;
    RETURN NEW;
END;
$$;
CREATE FUNCTION public.enforce_permanent_selling_surface_exclusivity() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    product_surface text;
BEGIN
    SELECT selling_surface INTO product_surface
    FROM products
    WHERE id = NEW.product_id;
    IF TG_TABLE_NAME = 'for_sales' THEN
        IF product_surface = 'auction' THEN
            RAISE EXCEPTION
                'product % cannot be used for for_sale: permanently claimed as auction',
                NEW.product_id
                USING ERRCODE = 'check_violation';
        END IF;
    ELSIF TG_TABLE_NAME = 'auctions' THEN
        IF product_surface = 'for_sale' THEN
            RAISE EXCEPTION
                'product % cannot be used for auction: permanently claimed as for_sale',
                NEW.product_id
                USING ERRCODE = 'check_violation';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
CREATE FUNCTION public.enforce_selling_surface_immutability() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF OLD.selling_surface IS NOT NULL AND NEW.selling_surface IS DISTINCT FROM OLD.selling_surface THEN
        RAISE EXCEPTION
            'selling_surface is immutable once claimed: cannot change from % to %',
            OLD.selling_surface, NEW.selling_surface
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;
CREATE FUNCTION public.enforce_single_for_sale_row_per_product() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    product_surface text;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended(NEW.product_id::text, 0));
    SELECT selling_surface INTO product_surface
    FROM products
    WHERE id = NEW.product_id;
    IF EXISTS (
        SELECT 1
        FROM for_sales
        WHERE product_id = NEW.product_id
          AND id <> NEW.id
    ) THEN
        RAISE EXCEPTION
            'product % already has a for_sale row; historical rows are immutable and cannot be replaced',
            NEW.product_id
            USING ERRCODE = 'check_violation';
    END IF;
    IF product_surface IS NULL THEN
        UPDATE products
        SET selling_surface = CASE WHEN TG_TABLE_NAME = 'for_sales' THEN 'for_sale' ELSE 'auction' END,
            updated_at = NOW()
        WHERE id = NEW.product_id;
    END IF;
    RETURN NEW;
END;
$$;
CREATE FUNCTION public.for_sales_bump_search_rev() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.search_rev := OLD.search_rev + 1;
    RETURN NEW;
END;
$$;
CREATE FUNCTION public.notifications_demote_deleted_actor() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    UPDATE notifications
    SET actor_kind = 'system', actor_id = NULL, actor_display = ''
    WHERE actor_id = OLD.id AND actor_kind = 'user';
    RETURN OLD;
END $$;
CREATE FUNCTION public.prevent_audit_records_mutation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        RAISE EXCEPTION 'audit_records rows are immutable (append-only audit trail)';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'audit_records rows are immutable (append-only audit trail)';
    END IF;
    RETURN NULL;
END;
$$;
CREATE FUNCTION public.prevent_commerce_violations_mutation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'commerce_violations rows are immutable (append-only history)';
END;
$$;
CREATE FUNCTION public.prevent_decisions_update() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'decisions rows are immutable (append-only governance history)';
END;
$$;
CREATE FUNCTION public.prevent_outbox_immutable_fields_mutation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id
       OR NEW.aggregate_type IS DISTINCT FROM OLD.aggregate_type
       OR NEW.aggregate_id IS DISTINCT FROM OLD.aggregate_id
       OR NEW.event_type IS DISTINCT FROM OLD.event_type
       OR NEW.event_version IS DISTINCT FROM OLD.event_version
       OR NEW.producer IS DISTINCT FROM OLD.producer
       OR NEW.occurred_at IS DISTINCT FROM OLD.occurred_at
       OR NEW.payload IS DISTINCT FROM OLD.payload
       OR NEW.idempotency_key IS DISTINCT FROM OLD.idempotency_key
       OR NEW.correlation_id IS DISTINCT FROM OLD.correlation_id
       OR NEW.causation_id IS DISTINCT FROM OLD.causation_id
       OR NEW.created_at IS DISTINCT FROM OLD.created_at THEN
        RAISE EXCEPTION 'outbox envelope fields are immutable after append';
    END IF;
    RETURN NEW;
END;
$$;
CREATE FUNCTION public.prevent_post_resource_occurrences_update() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'content_resource_occurrences rows are immutable';
END;
$$;
CREATE FUNCTION public.prevent_reports_update() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'reports rows are immutable (historical intake records)';
END;
$$;
CREATE FUNCTION public.products_bump_auctions_search_rev() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    target_id uuid;
BEGIN
    IF TG_OP = 'DELETE' THEN
        target_id := OLD.id;
    ELSE
        target_id := NEW.id;
    END IF;
    UPDATE auctions SET search_rev = search_rev + 1 WHERE product_id = target_id;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;
CREATE FUNCTION public.products_bump_for_sales_search_rev() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    target_id uuid;
BEGIN
    IF TG_OP = 'DELETE' THEN
        target_id := OLD.id;
    ELSE
        target_id := NEW.id;
    END IF;
    UPDATE for_sales SET search_rev = search_rev + 1 WHERE product_id = target_id;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;
CREATE FUNCTION public.sync_auctions_location() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    _user_id uuid;
    _province_id text;
    _city_id text;
    _clear boolean := false;
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.is_primary = true AND OLD.is_available_for_checkout = true THEN
            _user_id := OLD.user_id;
            _clear := true;
        ELSE
            RETURN OLD;
        END IF;
    ELSIF NEW.is_primary = true AND NEW.is_available_for_checkout = true THEN
        _user_id := NEW.user_id;
        _province_id := NEW.province_id;
        _city_id := NEW.city_id;
    ELSIF TG_OP = 'UPDATE' AND OLD.is_primary = true AND OLD.is_available_for_checkout = true
      AND (NEW.is_primary = false OR NEW.is_available_for_checkout = false) THEN
        _user_id := NEW.user_id;
        _clear := true;
    ELSE
        RETURN NEW;
    END IF;
    IF _clear THEN
        UPDATE auctions SET province_id = NULL, city_id = NULL WHERE seller_id = _user_id AND status IN ('scheduled', 'active', 'lapsed');
    ELSE
        UPDATE auctions SET province_id = _province_id, city_id = _city_id WHERE seller_id = _user_id AND status IN ('scheduled', 'active', 'lapsed');
    END IF;
    RETURN COALESCE(NEW, OLD);
END;
$$;
CREATE FUNCTION public.sync_for_sales_location() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    _user_id uuid;
    _province_id text;
    _city_id text;
    _clear boolean := false;
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.is_primary = true AND OLD.is_available_for_checkout = true THEN
            _user_id := OLD.user_id;
            _clear := true;
        ELSE
            RETURN OLD;
        END IF;
    ELSIF NEW.is_primary = true AND NEW.is_available_for_checkout = true THEN
        _user_id := NEW.user_id;
        _province_id := NEW.province_id;
        _city_id := NEW.city_id;
    ELSIF TG_OP = 'UPDATE' AND OLD.is_primary = true AND OLD.is_available_for_checkout = true
      AND (NEW.is_primary = false OR NEW.is_available_for_checkout = false) THEN
        _user_id := NEW.user_id;
        _clear := true;
    ELSE
        RETURN NEW;
    END IF;
    IF _clear THEN
        UPDATE for_sales SET province_id = NULL, city_id = NULL WHERE seller_id = _user_id AND status = 'active';
    ELSE
        UPDATE for_sales SET province_id = _province_id, city_id = _city_id WHERE seller_id = _user_id AND status = 'active';
    END IF;
    RETURN COALESCE(NEW, OLD);
END;
$$;
CREATE FUNCTION public.user_profiles_bump_users_search_rev() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        UPDATE users SET search_rev = search_rev + 1 WHERE id = OLD.user_id;
        RETURN OLD;
    END IF;
    UPDATE users SET search_rev = search_rev + 1 WHERE id = NEW.user_id;
    RETURN NEW;
END;
$$;
CREATE FUNCTION public.users_bump_search_rev() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.search_rev := OLD.search_rev + 1;
    RETURN NEW;
END;
$$;
CREATE TABLE public.addresses (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    nickname text NOT NULL,
    province_id text NOT NULL,
    province_name text NOT NULL,
    city_id text NOT NULL,
    city_name text NOT NULL,
    district_id text NOT NULL,
    district_name text NOT NULL,
    village_id text NOT NULL,
    village_name text NOT NULL,
    street_address text NOT NULL,
    postal_code text NOT NULL,
    latitude numeric(10,8),
    longitude numeric(11,8),
    is_primary boolean DEFAULT false NOT NULL,
    is_available_for_checkout boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    notes text,
    is_map_location_shared boolean DEFAULT false NOT NULL,
    CONSTRAINT addresses_map_shared_requires_coordinates_check CHECK (((is_map_location_shared = false) OR ((latitude IS NOT NULL) AND (longitude IS NOT NULL))))
);
CREATE TABLE public.appeals (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    appealed_by uuid NOT NULL,
    message text NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    reviewed_by uuid,
    admin_response text,
    reviewed_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    decision_id uuid,
    CONSTRAINT appeals_decision_id_required CHECK ((decision_id IS NOT NULL)),
    CONSTRAINT appeals_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'approved'::text, 'rejected'::text])))
);
CREATE TABLE public.auction_bids (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    auction_id uuid NOT NULL,
    bidder_id uuid NOT NULL,
    amount bigint NOT NULL,
    idempotency_key text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    recorded_at timestamp with time zone DEFAULT clock_timestamp(),
    CONSTRAINT auction_bids_amount_check CHECK ((amount > 0))
);
CREATE TABLE public.auctions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    seller_id uuid NOT NULL,
    order_id uuid,
    start_price bigint NOT NULL,
    bid_increment bigint NOT NULL,
    buy_now_price bigint,
    start_at timestamp with time zone NOT NULL,
    end_at timestamp with time zone NOT NULL,
    current_bid bigint,
    current_winner_id uuid,
    status public.auction_status_enum DEFAULT 'scheduled'::public.auction_status_enum NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    product_id uuid NOT NULL,
    anti_snipe_extension_seconds bigint DEFAULT 0 NOT NULL,
    shipping_resolved_at timestamp with time zone,
    seller_action_required boolean DEFAULT false NOT NULL,
    seller_quote_provided boolean DEFAULT false NOT NULL,
    settlement_method text,
    search_rev bigint DEFAULT 0 NOT NULL,
    province_id text,
    city_id text,
    CONSTRAINT auction_buy_now_has_no_winner CHECK (((settlement_method IS DISTINCT FROM 'buy_now'::text) OR (current_winner_id IS NULL))),
    CONSTRAINT auction_current_bid_valid CHECK (((current_bid IS NULL) OR (current_bid >= start_price))),
    CONSTRAINT auction_order_consistency CHECK (((order_id IS NULL) OR (status = 'ended'::public.auction_status_enum) OR (status = 'waiting_settlement'::public.auction_status_enum))),
    CONSTRAINT auction_settlement_method_valid CHECK (((settlement_method IS NULL) OR (settlement_method = ANY (ARRAY['bid_win'::text, 'buy_now'::text])))),
    CONSTRAINT auctions_bid_increment_check CHECK ((bid_increment > 0)),
    CONSTRAINT auctions_buy_now_price_check CHECK (((buy_now_price IS NULL) OR (buy_now_price >= (start_price + bid_increment)))),
    CONSTRAINT auctions_check CHECK (((buy_now_price IS NULL) OR (buy_now_price >= start_price))),
    CONSTRAINT auctions_check1 CHECK ((end_at > start_at)),
    CONSTRAINT auctions_start_price_check CHECK ((start_price >= 0))
);
CREATE TABLE public.audit_records (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    occurred_at timestamp with time zone DEFAULT now() NOT NULL,
    recorded_at timestamp with time zone DEFAULT now() NOT NULL,
    actor_type text NOT NULL,
    actor_id uuid,
    actor_ref text,
    action text NOT NULL,
    target_type text NOT NULL,
    target_id uuid NOT NULL,
    reason text,
    outcome text,
    source_domain text,
    metadata jsonb,
    correlation_id text,
    idempotency_key text,
    CONSTRAINT audit_records_action_nonempty CHECK ((length(btrim(action)) > 0)),
    CONSTRAINT audit_records_actor_present CHECK (((actor_id IS NOT NULL) OR ((actor_ref IS NOT NULL) AND (length(btrim(actor_ref)) > 0)))),
    CONSTRAINT audit_records_actor_type_check CHECK ((actor_type = ANY (ARRAY['admin'::text, 'user'::text, 'system'::text, 'worker'::text, 'service'::text]))),
    CONSTRAINT audit_records_target_type_nonempty CHECK ((length(btrim(target_type)) > 0))
);
CREATE TABLE public.auth_refresh_sessions (
    id uuid NOT NULL,
    user_id uuid NOT NULL,
    family_id uuid NOT NULL,
    jti uuid NOT NULL,
    token_hash text NOT NULL,
    status text NOT NULL,
    issued_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    consumed_at timestamp with time zone,
    revoked_at timestamp with time zone,
    reuse_detected_at timestamp with time zone,
    replaced_by_jti uuid,
    fcm_token_id uuid,
    device_id text,
    device_name text,
    platform text,
    app_version text,
    ip_hash text,
    user_agent text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT auth_refresh_sessions_status_check CHECK ((status = ANY (ARRAY['active'::text, 'consumed'::text, 'revoked'::text, 'reused'::text])))
);
CREATE TABLE public.bank_accounts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    bank_name text NOT NULL,
    bank_code text NOT NULL,
    account_number text NOT NULL,
    account_holder_name text NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    status public.bank_account_status_enum DEFAULT 'pending_review'::public.bank_account_status_enum NOT NULL,
    deleted_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.billing_transactions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    payer_id uuid NOT NULL,
    target_id uuid NOT NULL,
    type public.billing_type_enum NOT NULL,
    gross_amount bigint NOT NULL,
    platform_fee_percent integer NOT NULL,
    platform_fee_amount bigint NOT NULL,
    net_amount bigint NOT NULL,
    status public.billing_status_enum DEFAULT 'pending'::public.billing_status_enum NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT billing_transactions_gross_amount_check CHECK ((gross_amount >= 0)),
    CONSTRAINT billing_transactions_net_amount_check CHECK ((net_amount >= 0)),
    CONSTRAINT billing_transactions_platform_fee_amount_check CHECK ((platform_fee_amount >= 0)),
    CONSTRAINT billing_transactions_platform_fee_percent_check CHECK (((platform_fee_percent >= 0) AND (platform_fee_percent <= 100))),
    CONSTRAINT billing_transactions_promotion_funding_amount_positive CHECK (((type <> 'promotion_contract_funding'::public.billing_type_enum) OR (gross_amount > 0))),
    CONSTRAINT billing_transactions_promotion_funding_fee_zero CHECK (((type <> 'promotion_contract_funding'::public.billing_type_enum) OR ((platform_fee_percent = 0) AND (platform_fee_amount = 0))))
);
CREATE TABLE public.block_episodes (
    user_a uuid NOT NULL,
    user_b uuid NOT NULL,
    started_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT block_episodes_pair_order_check CHECK ((user_a < user_b))
);
CREATE TABLE public.block_follow_snapshots (
    user_a uuid NOT NULL,
    user_b uuid NOT NULL,
    follower_id uuid NOT NULL,
    following_id uuid NOT NULL,
    followed_at timestamp with time zone NOT NULL,
    captured_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT block_follow_snapshots_member_check CHECK ((((follower_id = user_a) AND (following_id = user_b)) OR ((follower_id = user_b) AND (following_id = user_a)))),
    CONSTRAINT block_follow_snapshots_pair_order_check CHECK ((user_a < user_b))
);
CREATE TABLE public.canonical_geographies (
    code text NOT NULL,
    level text NOT NULL,
    name text NOT NULL,
    parent_code text,
    postal_code text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT canonical_geographies_code_not_empty CHECK ((code <> ''::text)),
    CONSTRAINT canonical_geographies_level_vocabulary CHECK ((level = ANY (ARRAY['province'::text, 'regency'::text, 'district'::text, 'village'::text]))),
    CONSTRAINT canonical_geographies_name_not_empty CHECK ((name <> ''::text)),
    CONSTRAINT canonical_geographies_parent_by_level CHECK ((((level = 'province'::text) AND (parent_code IS NULL)) OR ((level <> 'province'::text) AND (parent_code IS NOT NULL))))
);
CREATE TABLE public.canonical_promotion_delivery_events (
    id uuid NOT NULL,
    contract_id uuid NOT NULL,
    target_type text NOT NULL,
    target_id uuid NOT NULL,
    viewer_id uuid NOT NULL,
    event_type text NOT NULL,
    server_occurred_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    exposure_id uuid,
    CONSTRAINT canonical_delivery_event_contract_required CHECK ((contract_id <> '00000000-0000-0000-0000-000000000000'::uuid)),
    CONSTRAINT canonical_delivery_event_target_required CHECK ((target_type <> ''::text)),
    CONSTRAINT canonical_delivery_event_type_valid CHECK ((event_type = ANY (ARRAY['included'::text, 'impression'::text, 'click'::text]))),
    CONSTRAINT canonical_delivery_event_viewer_required CHECK ((viewer_id <> '00000000-0000-0000-0000-000000000000'::uuid))
);
CREATE TABLE public.cases (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    subject_type public.moderation_target_type_enum NOT NULL,
    subject_id uuid NOT NULL,
    status public.case_status_enum DEFAULT 'open'::public.case_status_enum NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    closed_at timestamp with time zone,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.chat_media_assets (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    room_id uuid NOT NULL,
    uploader_id uuid NOT NULL,
    media_type public.chat_media_asset_type_enum NOT NULL,
    content_type text NOT NULL,
    storage_key text NOT NULL,
    thumbnail_storage_key text,
    byte_size bigint NOT NULL,
    width integer,
    height integer,
    duration_ms integer,
    status public.chat_media_asset_status_enum NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    finalized_at timestamp with time zone,
    deleted_at timestamp with time zone,
    deleted_by uuid,
    deletion_reason text,
    CONSTRAINT chat_media_assets_expires_chk CHECK ((expires_at > created_at))
);
CREATE TABLE public.chat_message_media_assets (
    message_id uuid NOT NULL,
    media_asset_id uuid NOT NULL,
    sort_order integer NOT NULL
);
CREATE TABLE public.chat_message_resource_occurrences (
    message_id uuid NOT NULL,
    operation public.chat_resource_occurrence_operation_enum NOT NULL,
    profile_source_id uuid,
    post_source_id uuid,
    for_sale_source_id uuid,
    auction_source_id uuid,
    fallback_snapshot jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    order_source_id uuid,
    CONSTRAINT chat_occurrence_exactly_one_source CHECK ((((((
CASE
    WHEN (profile_source_id IS NOT NULL) THEN 1
    ELSE 0
END +
CASE
    WHEN (post_source_id IS NOT NULL) THEN 1
    ELSE 0
END) +
CASE
    WHEN (for_sale_source_id IS NOT NULL) THEN 1
    ELSE 0
END) +
CASE
    WHEN (auction_source_id IS NOT NULL) THEN 1
    ELSE 0
END) +
CASE
    WHEN (order_source_id IS NOT NULL) THEN 1
    ELSE 0
END) = 1)),
    CONSTRAINT chat_occurrence_valid_operation CHECK ((((operation = 'direct_commerce_insert_chat'::public.chat_resource_occurrence_operation_enum) AND ((for_sale_source_id IS NOT NULL) OR (auction_source_id IS NOT NULL) OR (order_source_id IS NOT NULL))) OR (operation = 'share_to_chat'::public.chat_resource_occurrence_operation_enum)))
);
CREATE TABLE public.chat_messages (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    room_id uuid NOT NULL,
    sender_id uuid NOT NULL,
    message_type public.chat_message_type_enum NOT NULL,
    body text,
    attachment_json jsonb,
    idempotency_key text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    deleted_by uuid,
    deletion_reason text,
    reply_to_message_id uuid,
    reply_preview_json jsonb,
    command_fingerprint text NOT NULL,
    has_media boolean DEFAULT false NOT NULL,
    CONSTRAINT chat_messages_command_fingerprint_not_empty CHECK ((command_fingerprint <> ''::text))
);
CREATE TABLE public.chat_read_states (
    room_id uuid NOT NULL,
    user_id uuid NOT NULL,
    last_read_at timestamp with time zone NOT NULL,
    last_read_message_id uuid
);
CREATE TABLE public.chat_rooms (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    room_type public.chat_room_type_enum NOT NULL,
    participant_a uuid NOT NULL,
    participant_b uuid,
    linked_order_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    last_message_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT chat_rooms_check CHECK ((participant_a <> participant_b)),
    CONSTRAINT chat_rooms_check1 CHECK ((participant_a < participant_b)),
    CONSTRAINT chat_rooms_non_support_participant_b CHECK (((room_type = 'support'::public.chat_room_type_enum) OR (participant_b IS NOT NULL)))
);
CREATE TABLE public.comment_commerce_references (
    comment_id uuid NOT NULL,
    for_sale_id uuid,
    auction_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT comment_commerce_reference_exactly_one_source CHECK ((((for_sale_id IS NOT NULL) AND (auction_id IS NULL)) OR ((for_sale_id IS NULL) AND (auction_id IS NOT NULL))))
);
CREATE TABLE public.comment_likes (
    comment_id uuid NOT NULL,
    user_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.comment_media (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    comment_id uuid NOT NULL,
    storage_key text NOT NULL,
    media_url text NOT NULL,
    media_type public.comment_media_type_enum NOT NULL,
    "position" integer NOT NULL,
    byte_size bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    blurhash text,
    duration_ms integer,
    width integer,
    height integer,
    status text DEFAULT 'ready'::text NOT NULL,
    thumbnail_url text,
    CONSTRAINT comment_media_byte_size_check CHECK ((byte_size > 0)),
    CONSTRAINT comment_media_media_url_check CHECK ((char_length(media_url) > 0)),
    CONSTRAINT comment_media_position_check CHECK ((("position" >= 0) AND ("position" < 5))),
    CONSTRAINT comment_media_status_vocab_chk CHECK ((status = ANY (ARRAY['processing'::text, 'ready'::text, 'failed'::text]))),
    CONSTRAINT comment_media_storage_key_check CHECK ((char_length(storage_key) > 0)),
    CONSTRAINT comment_media_thumbnail_url_not_blank_chk CHECK (((thumbnail_url IS NULL) OR (btrim(thumbnail_url) <> ''::text)))
);
CREATE TABLE public.comments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    author_id uuid NOT NULL,
    body text,
    target_id uuid NOT NULL,
    target_type public.comment_target_type_enum DEFAULT 'post'::public.comment_target_type_enum NOT NULL,
    parent_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    edited_at timestamp with time zone
);
CREATE TABLE public.commerce_restrictions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    violation_count integer DEFAULT 1 NOT NULL,
    restricted_until timestamp with time zone NOT NULL,
    last_violation_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.commerce_violations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    violation_type text NOT NULL,
    source_type text NOT NULL,
    source_id uuid NOT NULL,
    reason text,
    metadata jsonb,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.configs (
    key text NOT NULL,
    value jsonb NOT NULL,
    description text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.decisions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    case_id uuid NOT NULL,
    decided_by uuid NOT NULL,
    outcome public.decision_outcome_enum NOT NULL,
    decision_note text,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.discount_usages (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    discount_id uuid NOT NULL,
    user_id uuid NOT NULL,
    order_id uuid NOT NULL,
    used_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.discounts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    code text NOT NULL,
    type public.discount_type_enum DEFAULT 'percentage'::public.discount_type_enum NOT NULL,
    value numeric NOT NULL,
    min_purchase numeric DEFAULT 0 NOT NULL,
    applies_to public.discount_applies_to_enum NOT NULL,
    seller_id uuid,
    valid_until timestamp with time zone NOT NULL,
    total_usage_limit integer DEFAULT 0 NOT NULL,
    current_usage_count integer DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    CONSTRAINT discounts_code_canonical_check CHECK (((char_length(code) >= 3) AND (char_length(code) <= 20) AND (translate(code, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789'::text, ''::text) = ''::text))),
    CONSTRAINT discounts_current_usage_count_check CHECK ((current_usage_count >= 0)),
    CONSTRAINT discounts_min_purchase_check CHECK ((min_purchase >= (0)::numeric)),
    CONSTRAINT discounts_total_usage_limit_check CHECK ((total_usage_limit >= 0)),
    CONSTRAINT discounts_value_check CHECK ((value > (0)::numeric))
);
CREATE TABLE public.enforcements (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    decision_id uuid NOT NULL,
    target_type public.moderation_target_type_enum NOT NULL,
    target_id uuid NOT NULL,
    status public.enforcement_status_enum DEFAULT 'pending'::public.enforcement_status_enum NOT NULL,
    attempt_count integer DEFAULT 0 NOT NULL,
    requested_at timestamp with time zone DEFAULT now() NOT NULL,
    started_at timestamp with time zone,
    finished_at timestamp with time zone,
    last_error text,
    next_attempt_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT enforcements_attempt_count_nonneg CHECK ((attempt_count >= 0))
);
CREATE TABLE public.escrows (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid NOT NULL,
    amount bigint NOT NULL,
    status public.escrow_status_enum DEFAULT 'holding'::public.escrow_status_enum NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    released_at timestamp with time zone,
    refunded_at timestamp with time zone,
    payment_id uuid,
    CONSTRAINT escrows_amount_check CHECK ((amount >= 0))
);
CREATE TABLE public.external_product_media (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    external_product_id uuid NOT NULL,
    media_type text NOT NULL,
    storage_key text NOT NULL,
    url text NOT NULL,
    thumbnail_url text,
    sort_order integer DEFAULT 0 NOT NULL,
    metadata jsonb,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT external_product_media_media_type_check CHECK ((media_type = ANY (ARRAY['image'::text, 'video'::text])))
);
CREATE TABLE public.external_product_review_history (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    external_product_id uuid NOT NULL,
    actor_admin_id uuid,
    actor_user_id uuid,
    from_status text,
    to_status text NOT NULL,
    reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT external_product_review_history_to_status_check CHECK ((to_status = ANY (ARRAY['draft'::text, 'pending_review'::text, 'approved'::text, 'rejected'::text, 'request_changes'::text, 'hidden'::text])))
);
CREATE TABLE public.external_products (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    owner_user_id uuid NOT NULL,
    title text NOT NULL,
    description text,
    external_url text NOT NULL,
    normalized_external_url text NOT NULL,
    review_status text DEFAULT 'draft'::text NOT NULL,
    rejection_reason text,
    unsafe_url_flag boolean DEFAULT false NOT NULL,
    submitted_at timestamp with time zone,
    approved_at timestamp with time zone,
    rejected_at timestamp with time zone,
    hidden_at timestamp with time zone,
    last_reviewed_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT external_products_review_status_check CHECK ((review_status = ANY (ARRAY['draft'::text, 'pending_review'::text, 'approved'::text, 'rejected'::text, 'request_changes'::text, 'hidden'::text])))
);
CREATE TABLE public.fcm_tokens (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    token text NOT NULL,
    device_info jsonb,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    platform text,
    device_id text NOT NULL,
    device_name text,
    app_version text,
    is_active boolean DEFAULT true NOT NULL,
    last_used_at timestamp with time zone
);
CREATE TABLE public.financial_accounts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid,
    account_type character varying NOT NULL,
    balance bigint DEFAULT 0 NOT NULL,
    currency character varying(8) DEFAULT 'IDR'::character varying NOT NULL,
    name character varying NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    holder_type text,
    holder_id uuid,
    CONSTRAINT financial_accounts_balance_nonneg CHECK ((balance >= 0)),
    CONSTRAINT financial_accounts_promotion_scope_check CHECK (((((account_type)::text = 'PROMOTION_ALLOCATION'::text) AND (user_id IS NOT NULL) AND (holder_type IS NOT NULL) AND (holder_id IS NOT NULL)) OR (((account_type)::text <> 'PROMOTION_ALLOCATION'::text) AND (holder_type IS NULL) AND (holder_id IS NULL))))
);
CREATE TABLE public.for_sales (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    product_id uuid NOT NULL,
    seller_id uuid NOT NULL,
    price_per_unit bigint NOT NULL,
    negotiation_enabled boolean DEFAULT false NOT NULL,
    status public.for_sale_status_enum DEFAULT 'active'::public.for_sale_status_enum NOT NULL,
    published_at timestamp with time zone,
    sold_at timestamp with time zone,
    withdrawn_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    quantity_available integer DEFAULT 1 NOT NULL,
    search_rev bigint DEFAULT 0 NOT NULL,
    province_id text,
    city_id text,
    lifecycle_seq bigint DEFAULT 0 NOT NULL,
    inventory_model text NOT NULL,
    visibility text DEFAULT 'public'::text NOT NULL,
    recipient_buyer_id uuid,
    CONSTRAINT for_sales_inventory_model_check CHECK ((inventory_model = ANY (ARRAY['unique'::text, 'inventory'::text]))),
    CONSTRAINT for_sales_lifecycle_seq_nonnegative CHECK ((lifecycle_seq >= 0)),
    CONSTRAINT for_sales_price_per_unit_check CHECK ((price_per_unit >= 0)),
    CONSTRAINT for_sales_quantity_available_nonnegative CHECK ((quantity_available >= 0)),
    CONSTRAINT for_sales_recipient_not_seller_check CHECK (((recipient_buyer_id IS NULL) OR (recipient_buyer_id <> seller_id))),
    CONSTRAINT for_sales_unique_quantity_check CHECK (((inventory_model <> 'unique'::text) OR (quantity_available <= 1))),
    CONSTRAINT for_sales_visibility_check CHECK ((visibility = ANY (ARRAY['private'::text, 'public'::text]))),
    CONSTRAINT for_sales_visibility_recipient_check CHECK ((((visibility = 'private'::text) AND (recipient_buyer_id IS NOT NULL)) OR ((visibility = 'public'::text) AND (recipient_buyer_id IS NULL))))
);
COMMENT ON COLUMN public.for_sales.inventory_model IS 'Persistent seller-selected inventory model (unique|inventory), independent of quantity_available; never inferred from stock quantity.';
COMMENT ON COLUMN public.for_sales.visibility IS 'Explicit For Sale visibility authority: private or public';
COMMENT ON COLUMN public.for_sales.recipient_buyer_id IS 'Exact target buyer for private For Sale; NULL for public';
CREATE TABLE public.idempotency_records (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    idempotency_key text NOT NULL,
    operation text NOT NULL,
    entity_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    user_id uuid,
    payload_hash text,
    response_data jsonb,
    expires_at timestamp with time zone,
    status text DEFAULT 'completed'::text
);
CREATE SEQUENCE public.ledger_entries_entry_sequence_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;
CREATE TABLE public.ledger_entries (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    transaction_id uuid NOT NULL,
    account_id uuid NOT NULL,
    entry_type character varying NOT NULL,
    amount bigint NOT NULL,
    balance_after bigint NOT NULL,
    created_at bigint NOT NULL,
    entry_sequence bigint DEFAULT nextval('public.ledger_entries_entry_sequence_seq'::regclass),
    CONSTRAINT ledger_entries_amount_positive CHECK ((amount > 0)),
    CONSTRAINT ledger_entries_entry_type_check CHECK (((entry_type)::text = ANY (ARRAY[('debit'::character varying)::text, ('credit'::character varying)::text])))
);
CREATE TABLE public.ledger_transactions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    idempotency_key character varying NOT NULL,
    reference_type character varying NOT NULL,
    reference_id uuid,
    order_id uuid,
    payment_id uuid,
    total_debit bigint NOT NULL,
    total_credit bigint NOT NULL,
    created_at bigint NOT NULL,
    CONSTRAINT ledger_transactions_balanced CHECK ((total_debit = total_credit)),
    CONSTRAINT ledger_transactions_total_credit_nonneg CHECK ((total_credit >= 0)),
    CONSTRAINT ledger_transactions_total_debit_nonneg CHECK ((total_debit >= 0))
);
CREATE TABLE public.media_staging (
    storage_key text NOT NULL,
    user_id uuid NOT NULL,
    intent_id text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    claimed_at timestamp with time zone
);
CREATE TABLE public.mention_occurrences (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    post_id uuid,
    comment_id uuid,
    user_id uuid NOT NULL,
    start_offset integer NOT NULL,
    end_offset integer NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT mention_occurrences_end_after_start CHECK ((end_offset > start_offset)),
    CONSTRAINT mention_occurrences_exactly_one_parent CHECK ((num_nonnulls(post_id, comment_id) = 1)),
    CONSTRAINT mention_occurrences_start_offset_non_negative CHECK ((start_offset >= 0))
);
CREATE TABLE public.negotiation_price_history (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    session_id uuid NOT NULL,
    proposal_sequence bigint NOT NULL,
    old_price bigint,
    new_price bigint NOT NULL,
    changed_by_user_id uuid NOT NULL,
    change_reason text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.negotiation_sessions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    resource_type public.negotiation_resource_enum NOT NULL,
    buyer_id uuid NOT NULL,
    seller_id uuid NOT NULL,
    status public.negotiation_status_enum DEFAULT 'active'::public.negotiation_status_enum NOT NULL,
    current_price bigint,
    expires_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    for_sale_id uuid,
    chat_room_id uuid,
    order_id uuid,
    accepted_price bigint,
    accepted_at timestamp with time zone,
    proposal_sequence bigint DEFAULT 0 NOT NULL
);
CREATE TABLE public.notification_delivery_log (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    notification_id uuid NOT NULL,
    user_id uuid NOT NULL,
    channel text NOT NULL,
    status text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.notifications (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    recipient_id uuid NOT NULL,
    actor_id uuid,
    type text NOT NULL,
    entity_id uuid NOT NULL,
    data jsonb,
    is_read boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    entity_type character varying DEFAULT ''::character varying NOT NULL,
    actor_kind public.notification_actor_kind_enum NOT NULL,
    actor_display text DEFAULT ''::text NOT NULL,
    actor_key uuid GENERATED ALWAYS AS (COALESCE(actor_id, '00000000-0000-0000-0000-000000000000'::uuid)) STORED,
    audience public.notification_audience_enum DEFAULT 'personal'::public.notification_audience_enum NOT NULL,
    CONSTRAINT notifications_actor_kind_shape CHECK (((actor_kind = 'user'::public.notification_actor_kind_enum) = (actor_id IS NOT NULL))),
    CONSTRAINT notifications_actor_not_system_caller CHECK (((actor_id IS NULL) OR (actor_id <> '00000000-0000-0000-0000-000000000001'::uuid)))
);
CREATE TABLE public.order_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid NOT NULL,
    unit_price_snapshot bigint NOT NULL,
    quantity integer NOT NULL,
    name text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    product_id uuid NOT NULL,
    variety text,
    size_cm integer,
    inventory_model text,
    CONSTRAINT order_items_inventory_model_check CHECK (((inventory_model IS NULL) OR (inventory_model = ANY (ARRAY['unique'::text, 'inventory'::text])))),
    CONSTRAINT order_items_quantity_check CHECK ((quantity > 0)),
    CONSTRAINT order_items_size_cm_check CHECK (((size_cm IS NULL) OR (size_cm > 0))),
    CONSTRAINT order_items_unit_price_snapshot_check CHECK ((unit_price_snapshot >= 0))
);
COMMENT ON COLUMN public.order_items.variety IS 'Immutable Product variety display snapshot at order creation (master display_name or custom text).';
COMMENT ON COLUMN public.order_items.size_cm IS 'Immutable Product size_cm snapshot at order creation; NULL means absent, never 0.';
COMMENT ON COLUMN public.order_items.inventory_model IS 'Immutable transaction model snapshot (unique|inventory); Auction orders snapshot unique. Never inferred from quantity.';
CREATE TABLE public.order_overdue_reminders (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid NOT NULL,
    tier text NOT NULL,
    sent_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT order_overdue_reminders_tier_check CHECK ((tier = ANY (ARRAY['tier1'::text, 'tier2'::text, 'tier3'::text])))
);
CREATE TABLE public.order_ratings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid NOT NULL,
    buyer_id uuid NOT NULL,
    seller_id uuid NOT NULL,
    rating_value integer NOT NULL,
    comment text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    invalidated_at timestamp with time zone,
    CONSTRAINT order_ratings_rating_value_check CHECK (((rating_value >= 1) AND (rating_value <= 5)))
);
CREATE TABLE public.order_shipping_proofs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid NOT NULL,
    seller_id uuid NOT NULL,
    media_url text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.order_summaries (
    id uuid NOT NULL,
    buyer_id uuid NOT NULL,
    seller_id uuid NOT NULL,
    source_type text DEFAULT ''::text NOT NULL,
    source_id uuid,
    status text DEFAULT ''::text NOT NULL,
    subtotal bigint DEFAULT 0 NOT NULL,
    shipping_total bigint DEFAULT 0 NOT NULL,
    commission_amount bigint DEFAULT 0 NOT NULL,
    buyer_funded_base_amount bigint DEFAULT 0 NOT NULL,
    refunded_amount bigint DEFAULT 0 NOT NULL,
    shipping_option_name text DEFAULT ''::text NOT NULL,
    shipping_transport_type text DEFAULT ''::text NOT NULL,
    auto_release_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    service_fee_amount bigint DEFAULT 0 NOT NULL,
    total_payable_amount bigint DEFAULT 0 NOT NULL,
    media_snapshot jsonb DEFAULT '[]'::jsonb NOT NULL,
    CONSTRAINT order_summaries_media_snapshot_is_array CHECK ((jsonb_typeof(media_snapshot) = 'array'::text))
);
CREATE TABLE public.orders (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    buyer_id uuid NOT NULL,
    seller_id uuid NOT NULL,
    source_type public.order_source_enum NOT NULL,
    source_id uuid NOT NULL,
    negotiation_id uuid,
    quantity integer NOT NULL,
    unit_price bigint NOT NULL,
    subtotal bigint NOT NULL,
    shipping_total bigint NOT NULL,
    commission_percent integer NOT NULL,
    commission_amount bigint NOT NULL,
    shipping_option_id uuid,
    shipping_option_name text,
    shipping_transport_type text,
    shipping_quote_id uuid,
    shipping_quote_price bigint,
    preparation_time_snapshot public.preparation_time_enum,
    ready_to_ship_by timestamp with time zone,
    status public.order_status_enum NOT NULL,
    auto_release_at timestamp with time zone,
    completed_at timestamp with time zone,
    payment_expires_at timestamp with time zone,
    order_number text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    pricing_token_id uuid,
    confirmation_extension_used boolean DEFAULT false NOT NULL,
    confirmation_extended_at timestamp with time zone,
    idempotency_key text,
    address_snapshot jsonb,
    tracking_number text,
    proof_type text,
    shipping_proof_media text,
    shipping_note text,
    shipping_source text,
    shipping_origin_snapshot jsonb,
    service_fee_amount bigint DEFAULT 0 NOT NULL,
    total_payable_amount bigint DEFAULT 0 NOT NULL,
    buyer_funded_base_amount bigint DEFAULT 0 NOT NULL,
    payment_method_code text,
    seller_store_name_snapshot text NOT NULL,
    sender_name text NOT NULL,
    sender_phone text NOT NULL,
    recipient_name text NOT NULL,
    recipient_phone text NOT NULL,
    cancel_reason text,
    media_snapshot jsonb DEFAULT '[]'::jsonb NOT NULL,
    CONSTRAINT orders_cancel_reason_len_check CHECK (((cancel_reason IS NULL) OR (char_length(cancel_reason) <= 500))),
    CONSTRAINT orders_check1 CHECK ((subtotal = (quantity * unit_price))),
    CONSTRAINT orders_commission_amount_check CHECK ((commission_amount >= 0)),
    CONSTRAINT orders_commission_percent_check CHECK (((commission_percent >= 0) AND (commission_percent <= 100))),
    CONSTRAINT orders_completed_requires_completed_at CHECK (((status <> 'completed'::public.order_status_enum) OR (completed_at IS NOT NULL))),
    CONSTRAINT orders_media_snapshot_is_array CHECK ((jsonb_typeof(media_snapshot) = 'array'::text)),
    CONSTRAINT orders_quantity_check CHECK ((quantity > 0)),
    CONSTRAINT orders_shipping_total_check CHECK ((shipping_total >= 0)),
    CONSTRAINT orders_subtotal_check CHECK ((subtotal >= 0)),
    CONSTRAINT orders_unit_price_check CHECK ((unit_price >= 0))
);
CREATE TABLE public.outbox (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    aggregate_type text NOT NULL,
    aggregate_id uuid NOT NULL,
    event_type text NOT NULL,
    payload jsonb NOT NULL,
    status public.outbox_status_enum DEFAULT 'pending'::public.outbox_status_enum NOT NULL,
    retry_count integer DEFAULT 0 NOT NULL,
    next_attempt_at timestamp with time zone,
    idempotency_key text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    last_error text,
    dead_letter_at timestamp with time zone,
    event_version integer DEFAULT 1 NOT NULL,
    producer text NOT NULL,
    occurred_at timestamp with time zone DEFAULT now() NOT NULL,
    correlation_id text,
    causation_id text,
    claimed_at timestamp with time zone,
    processed_at timestamp with time zone,
    CONSTRAINT outbox_event_version_positive CHECK ((event_version > 0)),
    CONSTRAINT outbox_idempotency_key_nonempty CHECK ((length(btrim(idempotency_key)) > 0)),
    CONSTRAINT outbox_producer_nonempty CHECK ((length(btrim(producer)) > 0)),
    CONSTRAINT outbox_retry_count_check CHECK ((retry_count >= 0))
);
CREATE TABLE public.outbox_archive (
    id uuid NOT NULL,
    aggregate_type text,
    aggregate_id uuid,
    event_type text NOT NULL,
    payload jsonb NOT NULL,
    status public.outbox_status_enum NOT NULL,
    retry_count integer NOT NULL,
    next_attempt_at timestamp with time zone,
    idempotency_key text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    archived_at timestamp with time zone DEFAULT now() NOT NULL,
    last_error text,
    dead_letter_at timestamp with time zone,
    event_version integer DEFAULT 1 NOT NULL,
    producer text NOT NULL,
    occurred_at timestamp with time zone NOT NULL,
    correlation_id text,
    causation_id text,
    processed_at timestamp with time zone
);
CREATE TABLE public.outbox_consumer_inbox (
    consumer_name text NOT NULL,
    event_id uuid NOT NULL,
    event_type text NOT NULL,
    processed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT outbox_consumer_inbox_consumer_nonempty CHECK ((length(btrim(consumer_name)) > 0))
);
CREATE TABLE public.payment_attempts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid NOT NULL,
    user_id uuid NOT NULL,
    attempt_at timestamp with time zone NOT NULL,
    checkout_started boolean DEFAULT false NOT NULL,
    payment_method_selected text,
    gateway_reached boolean DEFAULT false NOT NULL,
    status text NOT NULL,
    failure_reason text,
    gateway_provider text NOT NULL,
    gateway_transaction_id text,
    time_to_checkout_seconds integer,
    time_in_payment_seconds integer,
    user_agent text,
    ip_address text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.payment_methods (
    method_code text NOT NULL,
    display_name text NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    fee_type text NOT NULL,
    flat_amount_rupiah bigint DEFAULT 0 NOT NULL,
    percent_bps integer DEFAULT 0 NOT NULL,
    min_fee_rupiah bigint,
    max_fee_rupiah bigint,
    midtrans_channels text[] DEFAULT ARRAY[]::text[] NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    rate_source text DEFAULT 'public_baseline'::text NOT NULL,
    rate_source_note text,
    merchant_verified_at timestamp with time zone,
    CONSTRAINT payment_methods_fee_type_check CHECK ((fee_type = ANY (ARRAY['flat'::text, 'percent'::text, 'percent_plus_flat'::text]))),
    CONSTRAINT payment_methods_flat_amount_nonnegative CHECK ((flat_amount_rupiah >= 0)),
    CONSTRAINT payment_methods_max_fee_nonnegative CHECK (((max_fee_rupiah IS NULL) OR (max_fee_rupiah >= 0))),
    CONSTRAINT payment_methods_min_fee_nonnegative CHECK (((min_fee_rupiah IS NULL) OR (min_fee_rupiah >= 0))),
    CONSTRAINT payment_methods_percent_bps_nonnegative CHECK ((percent_bps >= 0)),
    CONSTRAINT payment_methods_rate_source_check CHECK ((rate_source = ANY (ARRAY['public_baseline'::text, 'merchant_verified'::text, 'manual_override'::text])))
);
CREATE TABLE public.payment_webhook_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    provider text NOT NULL,
    event_id text NOT NULL,
    midtrans_order_id text,
    payment_id uuid,
    signature_key text NOT NULL,
    payload jsonb NOT NULL,
    status public.payment_webhook_status_enum DEFAULT 'pending'::public.payment_webhook_status_enum NOT NULL,
    error_message text,
    received_at timestamp with time zone DEFAULT now() NOT NULL,
    processed_at timestamp with time zone,
    notification_key text NOT NULL
);
COMMENT ON COLUMN public.payment_webhook_events.event_id IS 'Midtrans gateway TRANSACTION reference (transaction_id). NOT unique: one transaction produces several notifications (status transitions), each stored as its own row keyed by notification_key.';
COMMENT ON COLUMN public.payment_webhook_events.notification_key IS 'Canonical identity of ONE Midtrans notification, derived from its signal-defining fields (md5 of the 0x1F-joined tuple defined in migration 000098). Uniqueness authority: identical redelivery dedups, a different status/refund is a distinct event. Mirror: pkg/midtrans.NotificationIdentity.';
CREATE TABLE public.payments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    payment_number text NOT NULL,
    midtrans_order_id text NOT NULL,
    gross_amount bigint NOT NULL,
    status public.payment_status_enum DEFAULT 'pending'::public.payment_status_enum NOT NULL,
    reference_type text NOT NULL,
    reference_id uuid NOT NULL,
    payment_url text,
    transaction_id text,
    payment_type text,
    paid_at timestamp with time zone,
    expired_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    price_snapshot_id uuid,
    service_fee_amount bigint DEFAULT 0 NOT NULL,
    payment_method_code text,
    subscription_duration_days integer,
    CONSTRAINT payments_reference_type_check CHECK ((reference_type = ANY (ARRAY['order'::text, 'billing'::text, 'subscription'::text]))),
    CONSTRAINT payments_subscription_duration_positive CHECK (((subscription_duration_days IS NULL) OR (subscription_duration_days > 0)))
);
COMMENT ON COLUMN public.payments.payment_method_code IS 'Canonical payment method selected by the buyer before this payment was created. Set by every flow that carries a payment-method fee: order, billing (promote balance top-up), and seller subscription.';
COMMENT ON COLUMN public.payments.subscription_duration_days IS 'Purchased seller-subscription entitlement length in days, snapshotted at initiation. NON-NULL only for reference_type = subscription. A later config change never alters an already-purchased entitlement.';
CREATE TABLE public.platform_configs (
    key text NOT NULL,
    value_numeric numeric,
    value_text text,
    updated_by uuid,
    updated_at bigint DEFAULT (EXTRACT(epoch FROM now()))::bigint NOT NULL
);
CREATE TABLE public.post_hashtags (
    post_id uuid NOT NULL,
    hashtag text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.post_likes (
    post_id uuid NOT NULL,
    user_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.post_media (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    post_id uuid NOT NULL,
    media_url text NOT NULL,
    media_type public.media_type_enum NOT NULL,
    "position" integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    blurhash text,
    duration_ms integer,
    width integer,
    height integer,
    status text DEFAULT 'ready'::text NOT NULL,
    thumbnail_url text,
    CONSTRAINT post_media_status_vocab_chk CHECK ((status = ANY (ARRAY['processing'::text, 'ready'::text, 'failed'::text]))),
    CONSTRAINT post_media_thumbnail_url_not_blank_chk CHECK (((thumbnail_url IS NULL) OR (btrim(thumbnail_url) <> ''::text)))
);
CREATE TABLE public.post_resource_occurrences (
    post_id uuid NOT NULL,
    actor_id uuid NOT NULL,
    operation public.post_resource_occurrence_operation_enum NOT NULL,
    profile_source_id uuid,
    post_source_id uuid,
    for_sale_source_id uuid,
    auction_source_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT post_resource_occurrence_exactly_one_source CHECK (((((
CASE
    WHEN (profile_source_id IS NOT NULL) THEN 1
    ELSE 0
END +
CASE
    WHEN (post_source_id IS NOT NULL) THEN 1
    ELSE 0
END) +
CASE
    WHEN (for_sale_source_id IS NOT NULL) THEN 1
    ELSE 0
END) +
CASE
    WHEN (auction_source_id IS NOT NULL) THEN 1
    ELSE 0
END) = 1)),
    CONSTRAINT post_resource_occurrence_no_self_reference CHECK (((post_source_id IS NULL) OR (post_source_id <> post_id))),
    CONSTRAINT post_resource_occurrence_operation_compatibility CHECK (((operation = 'share_to_feed'::public.post_resource_occurrence_operation_enum) OR ((operation = 'direct_commerce_insert_post'::public.post_resource_occurrence_operation_enum) AND ((for_sale_source_id IS NOT NULL) OR (auction_source_id IS NOT NULL)))))
);
CREATE TABLE public.post_tagged_users (
    post_id uuid NOT NULL,
    user_id uuid NOT NULL,
    "position" integer NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT post_tagged_users_position_non_negative CHECK (("position" >= 0))
);
CREATE TABLE public.posts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    author_id uuid NOT NULL,
    status public.post_status_enum DEFAULT 'active'::public.post_status_enum NOT NULL,
    caption text,
    city text,
    province text,
    is_hidden boolean DEFAULT false NOT NULL,
    original_author_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    search_vector tsvector GENERATED ALWAYS AS (setweight(to_tsvector('simple'::regconfig, COALESCE(caption, ''::text)), 'A'::"char")) STORED,
    visibility public.post_visibility_enum DEFAULT 'public'::public.post_visibility_enum NOT NULL,
    deletion_source text,
    location_label text,
    latitude numeric(10,8),
    longitude numeric(11,8),
    CONSTRAINT posts_deletion_source_check CHECK (((deletion_source IS NULL) OR (deletion_source = ANY (ARRAY['user'::text, 'moderation'::text])))),
    CONSTRAINT posts_location_label_length_check CHECK (((location_label IS NULL) OR (char_length(location_label) <= 200))),
    CONSTRAINT posts_location_pair_check CHECK (((latitude IS NULL) = (longitude IS NULL)))
);
CREATE TABLE public.pricing_tokens (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    token uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    quantity integer NOT NULL,
    unit_price bigint NOT NULL,
    subtotal bigint NOT NULL,
    shipping_total bigint NOT NULL,
    commission_percent bigint NOT NULL,
    commission_amount bigint NOT NULL,
    escrow_amount bigint NOT NULL,
    discount_code text,
    discount_type text,
    discount_value numeric,
    discount_amount bigint DEFAULT 0 NOT NULL,
    shipping_option_id uuid NOT NULL,
    shipping_option_name text NOT NULL,
    shipping_transport_type text NOT NULL,
    address_id uuid NOT NULL,
    address_snapshot jsonb NOT NULL,
    negotiation_id uuid,
    auction_id uuid,
    discounted_product_amount bigint NOT NULL,
    is_used boolean DEFAULT false NOT NULL,
    used_at timestamp with time zone,
    order_id uuid,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    source_type public.sale_surface_type_enum,
    source_id uuid,
    product_id uuid,
    service_fee_amount bigint DEFAULT 0 NOT NULL,
    total_payable_amount bigint DEFAULT 0 NOT NULL,
    shipping_quote_id uuid,
    chat_id uuid,
    discount_id uuid
);
COMMENT ON COLUMN public.pricing_tokens.discount_id IS 'Discount row identity captured at preview time for atomic usage recording; intentionally not an FK because the token is an immutable price snapshot.';
CREATE TABLE public.product_shipping_options (
    product_id uuid NOT NULL,
    shipping_option_id uuid NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.product_view_events (
    id uuid NOT NULL,
    product_id uuid NOT NULL,
    viewer_user_id uuid,
    viewed_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.products (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    seller_id uuid NOT NULL,
    title text NOT NULL,
    description text NOT NULL,
    media_urls jsonb DEFAULT '[]'::jsonb NOT NULL,
    size_cm integer,
    age_months integer,
    gender text NOT NULL,
    breeder text,
    bloodline text,
    certificates text[] DEFAULT ARRAY[]::text[] NOT NULL,
    preparation_time public.preparation_time_enum NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    selling_surface text,
    variety_id uuid,
    variety_custom text,
    CONSTRAINT products_gender_canonical CHECK ((gender = ANY (ARRAY['male'::text, 'female'::text, 'unknown'::text]))),
    CONSTRAINT products_media_urls_check CHECK ((jsonb_typeof(media_urls) = 'array'::text)),
    CONSTRAINT products_selling_surface_check CHECK (((selling_surface = ANY (ARRAY['for_sale'::text, 'auction'::text])) OR (selling_surface IS NULL))),
    CONSTRAINT products_variety_custom_not_blank CHECK (((variety_custom IS NULL) OR ((variety_custom <> ''::text) AND (variety_custom = btrim(variety_custom))))),
    CONSTRAINT products_variety_source_exclusive CHECK ((((variety_id IS NOT NULL) AND (variety_custom IS NULL)) OR ((variety_id IS NULL) AND (variety_custom IS NOT NULL))))
);
COMMENT ON COLUMN public.products.selling_surface IS 'Canonical selling-surface ownership. NULL = unattached. ';
CREATE TABLE public.projection_tracker (
    outbox_event_id uuid NOT NULL,
    event_type text NOT NULL,
    processed_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.promotion_contract_creative_media (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    creative_id uuid NOT NULL,
    asset_id uuid NOT NULL,
    sort_order integer NOT NULL,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT promotion_contract_creative_media_sort_nonnegative CHECK ((sort_order >= 0))
);
CREATE TABLE public.promotion_contract_creatives (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    contract_id uuid NOT NULL,
    object_name text NOT NULL,
    headline text NOT NULL,
    description text,
    cta_type text NOT NULL,
    destination_url text NOT NULL,
    normalized_destination_url text NOT NULL,
    content_hash text NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    invalid_reason text,
    invalidated_at timestamp with time zone,
    invalidated_by uuid,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    updated_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT promotion_contract_creatives_cta_vocab CHECK ((cta_type = ANY (ARRAY['LEARN_MORE'::text, 'VISIT_WEBSITE'::text, 'SHOP_NOW'::text, 'REGISTER'::text, 'LEGACY_UNSPECIFIED'::text]))),
    CONSTRAINT promotion_contract_creatives_invalid_state CHECK ((((status = 'active'::text) AND (invalid_reason IS NULL) AND (invalidated_at IS NULL) AND (invalidated_by IS NULL)) OR ((status = 'invalid'::text) AND (invalid_reason IS NOT NULL) AND (invalidated_at IS NOT NULL)))),
    CONSTRAINT promotion_contract_creatives_status_vocab CHECK ((status = ANY (ARRAY['active'::text, 'invalid'::text])))
);
CREATE TABLE public.promotion_contract_geographies (
    contract_id uuid NOT NULL,
    city_id text NOT NULL,
    city_name text NOT NULL,
    province_id text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT promotion_contract_geographies_city_id_check CHECK ((city_id <> ''::text)),
    CONSTRAINT promotion_contract_geographies_province_id_check CHECK ((province_id <> ''::text))
);
CREATE TABLE public.promotion_contract_review_history (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    contract_id uuid NOT NULL,
    from_status text,
    to_status text NOT NULL,
    action text NOT NULL,
    actor_type text NOT NULL,
    actor_user_id uuid,
    reason text,
    metadata jsonb,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT promotion_contract_review_history_action CHECK ((action = ANY (ARRAY['submit'::text, 'approve'::text, 'reject'::text, 'withdraw'::text, 'admin_stop'::text, 'creative_invalidate'::text, 'creative_restore'::text, 'legacy_implicit_approval'::text, 'system_auto_pause'::text]))),
    CONSTRAINT promotion_contract_review_history_actor CHECK ((((actor_type = 'seller'::text) AND (actor_user_id IS NOT NULL)) OR ((actor_type = 'admin'::text) AND (actor_user_id IS NOT NULL)) OR ((actor_type = 'system'::text) AND (actor_user_id IS NULL)))),
    CONSTRAINT promotion_contract_review_history_actor_type CHECK ((actor_type = ANY (ARRAY['seller'::text, 'admin'::text, 'system'::text])))
);
CREATE TABLE public.promotion_contract_targets (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    contract_id uuid NOT NULL,
    target_type public.promotion_target_type_enum NOT NULL,
    target_id uuid NOT NULL,
    "position" integer NOT NULL,
    added_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT promotion_contract_targets_position_range CHECK ((("position" >= 0) AND ("position" < 10)))
);
CREATE TABLE public.promotion_contracts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    seller_id uuid NOT NULL,
    kind public.promotion_contract_kind_enum NOT NULL,
    status public.promotion_contract_status_enum DEFAULT 'pending_review'::public.promotion_contract_status_enum NOT NULL,
    budget_rupiah bigint NOT NULL,
    cpm_rupiah bigint NOT NULL,
    planned_start timestamp with time zone,
    planned_finish timestamp with time zone,
    allocation_account_id uuid NOT NULL,
    finalized_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    duration_days bigint NOT NULL,
    credit_applied_rupiah bigint DEFAULT 0 NOT NULL,
    amount_due_rupiah bigint NOT NULL,
    funding_expires_at timestamp with time zone,
    paused_at timestamp with time zone,
    total_paused_seconds bigint DEFAULT 0 NOT NULL,
    terminal_reason text,
    pause_reason text,
    submitted_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    approved_at timestamp with time zone,
    rejected_at timestamp with time zone,
    reviewed_at timestamp with time zone,
    approved_by uuid,
    rejected_by uuid,
    review_reason text,
    approval_source text,
    CONSTRAINT promotion_contracts_amount_due_nonnegative CHECK ((amount_due_rupiah >= 0)),
    CONSTRAINT promotion_contracts_approval_actor CHECK ((((approval_source = 'admin'::text) AND (approved_by IS NOT NULL)) OR ((approval_source = 'legacy_implicit'::text) AND (approved_by IS NULL)) OR (approval_source IS NULL))),
    CONSTRAINT promotion_contracts_approval_source_vocab CHECK (((approval_source IS NULL) OR (approval_source = ANY (ARRAY['admin'::text, 'legacy_implicit'::text])))),
    CONSTRAINT promotion_contracts_budget_positive CHECK ((budget_rupiah > 0)),
    CONSTRAINT promotion_contracts_cpm_positive CHECK ((cpm_rupiah > 0)),
    CONSTRAINT promotion_contracts_credit_applied_nonnegative CHECK ((credit_applied_rupiah >= 0)),
    CONSTRAINT promotion_contracts_duration_positive CHECK ((duration_days > 0)),
    CONSTRAINT promotion_contracts_finish_after_start CHECK ((planned_finish > planned_start)),
    CONSTRAINT promotion_contracts_funding_deadline_after_approval CHECK (((funding_expires_at IS NULL) OR (approved_at IS NULL) OR (funding_expires_at > approved_at))),
    CONSTRAINT promotion_contracts_funding_deadline_after_creation CHECK (((funding_expires_at IS NULL) OR (funding_expires_at > created_at))),
    CONSTRAINT promotion_contracts_pause_reason_kind CHECK (((pause_reason IS DISTINCT FROM 'TARGET_INELIGIBLE'::text) OR (kind = 'external'::public.promotion_contract_kind_enum))),
    CONSTRAINT promotion_contracts_pause_reason_state CHECK (((pause_reason IS NULL) OR (status = ANY (ARRAY['paused'::public.promotion_contract_status_enum, 'finalized'::public.promotion_contract_status_enum])))),
    CONSTRAINT promotion_contracts_pause_reason_vocab CHECK (((pause_reason IS NULL) OR (pause_reason = ANY (ARRAY['SELLER_REQUESTED'::text, 'TARGET_INELIGIBLE'::text])))),
    CONSTRAINT promotion_contracts_paused_at_state CHECK (((status <> 'paused'::public.promotion_contract_status_enum) OR (paused_at IS NOT NULL))),
    CONSTRAINT promotion_contracts_planned_window_state CHECK ((((status = ANY (ARRAY['pending_review'::public.promotion_contract_status_enum, 'rejected'::public.promotion_contract_status_enum, 'prepared'::public.promotion_contract_status_enum])) AND (planned_start IS NULL) AND (planned_finish IS NULL)) OR ((status = ANY (ARRAY['active'::public.promotion_contract_status_enum, 'paused'::public.promotion_contract_status_enum, 'finalizing'::public.promotion_contract_status_enum])) AND (planned_start IS NOT NULL) AND (planned_finish IS NOT NULL) AND (planned_finish > planned_start)) OR (status = 'finalized'::public.promotion_contract_status_enum))),
    CONSTRAINT promotion_contracts_rejection_state CHECK (((status <> 'rejected'::public.promotion_contract_status_enum) OR ((rejected_at IS NOT NULL) AND (rejected_by IS NOT NULL) AND (review_reason IS NOT NULL)))),
    CONSTRAINT promotion_contracts_review_funding_state CHECK ((((status = 'pending_review'::public.promotion_contract_status_enum) AND (credit_applied_rupiah = 0) AND (amount_due_rupiah = 0) AND (funding_expires_at IS NULL) AND (approved_at IS NULL) AND (approved_by IS NULL) AND (approval_source IS NULL) AND (rejected_at IS NULL) AND (rejected_by IS NULL) AND (review_reason IS NULL) AND (planned_start IS NULL) AND (planned_finish IS NULL)) OR ((status = 'rejected'::public.promotion_contract_status_enum) AND (credit_applied_rupiah = 0) AND (amount_due_rupiah = 0) AND (funding_expires_at IS NULL) AND (approved_at IS NULL) AND (approved_by IS NULL) AND (approval_source IS NULL) AND (rejected_at IS NOT NULL) AND (rejected_by IS NOT NULL) AND (review_reason IS NOT NULL) AND (planned_start IS NULL) AND (planned_finish IS NULL) AND (terminal_reason IS NULL)) OR ((status = ANY (ARRAY['prepared'::public.promotion_contract_status_enum, 'active'::public.promotion_contract_status_enum, 'paused'::public.promotion_contract_status_enum, 'finalizing'::public.promotion_contract_status_enum])) AND (approved_at IS NOT NULL) AND (approval_source IS NOT NULL) AND (funding_expires_at IS NOT NULL) AND ((credit_applied_rupiah + amount_due_rupiah) = budget_rupiah)) OR ((status = 'finalized'::public.promotion_contract_status_enum) AND (((approved_at IS NULL) AND (approval_source IS NULL) AND (credit_applied_rupiah = 0) AND (amount_due_rupiah = 0) AND (funding_expires_at IS NULL) AND (planned_start IS NULL) AND (planned_finish IS NULL)) OR ((approved_at IS NOT NULL) AND (approval_source IS NOT NULL) AND ((credit_applied_rupiah + amount_due_rupiah) = budget_rupiah)))))),
    CONSTRAINT promotion_contracts_terminal_reason_kind CHECK (((terminal_reason IS DISTINCT FROM 'TARGET_INELIGIBLE'::text) OR (kind = 'internal'::public.promotion_contract_kind_enum))),
    CONSTRAINT promotion_contracts_terminal_reason_vocab CHECK (((terminal_reason IS NULL) OR (terminal_reason = ANY (ARRAY['PAYMENT_EXPIRED'::text, 'FUNDING_FAILED'::text, 'SCHEDULE_COMPLETED'::text, 'SELLER_STOPPED'::text, 'ADMIN_STOPPED'::text, 'TARGET_INELIGIBLE'::text])))),
    CONSTRAINT promotion_contracts_total_paused_nonnegative CHECK ((total_paused_seconds >= 0))
);
CREATE TABLE public.promotion_creative_media_assets (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    owner_user_id uuid NOT NULL,
    media_type text NOT NULL,
    storage_key text NOT NULL,
    url text NOT NULL,
    thumbnail_url text,
    metadata jsonb,
    origin text NOT NULL,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT promotion_creative_media_assets_media_type CHECK ((media_type = ANY (ARRAY['image'::text, 'video'::text]))),
    CONSTRAINT promotion_creative_media_assets_origin CHECK ((origin = ANY (ARRAY['upload'::text, 'legacy_backfill'::text])))
);
CREATE TABLE public.promotion_cutover_freeze (
    id smallint NOT NULL,
    frozen boolean DEFAULT false NOT NULL,
    generation bigint DEFAULT 0 NOT NULL,
    frozen_at timestamp with time zone,
    frozen_by uuid,
    reason text,
    updated_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT promotion_cutover_freeze_id_check CHECK ((id = 1))
);
CREATE TABLE public.promotion_delivery_tickets (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    contract_id uuid NOT NULL,
    target_type public.promotion_target_type_enum NOT NULL,
    target_id uuid NOT NULL,
    viewer_id uuid NOT NULL,
    status public.promotion_ticket_status_enum DEFAULT 'issued'::public.promotion_ticket_status_enum NOT NULL,
    issued_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    consumed_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    surface text DEFAULT 'legacy'::text NOT NULL,
    placement text DEFAULT 'legacy'::text NOT NULL,
    CONSTRAINT promotion_delivery_tickets_expires_after_issued CHECK ((expires_at > issued_at)),
    CONSTRAINT promotion_delivery_tickets_placement_valid CHECK ((placement = ANY (ARRAY['legacy'::text, 'feed_slot_1'::text, 'feed_slot_2'::text, 'marketplace_for_sale'::text, 'marketplace_auction'::text]))),
    CONSTRAINT promotion_delivery_tickets_surface_valid CHECK ((surface = ANY (ARRAY['legacy'::text, 'feed'::text, 'marketplace'::text])))
);
CREATE TABLE public.promotion_qualified_impressions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    ticket_id uuid NOT NULL,
    contract_id uuid NOT NULL,
    allocation_account_id uuid NOT NULL,
    target_type public.promotion_target_type_enum NOT NULL,
    target_id uuid NOT NULL,
    sequence_n bigint NOT NULL,
    charge_rupiah bigint NOT NULL,
    server_occurred_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    surface text DEFAULT 'legacy'::text NOT NULL,
    placement text DEFAULT 'legacy'::text NOT NULL,
    evidence_id uuid,
    min_visible_fraction double precision,
    continuous_ms bigint,
    sample_count integer,
    CONSTRAINT promotion_qualified_impressions_charge_non_negative CHECK ((charge_rupiah >= 0)),
    CONSTRAINT promotion_qualified_impressions_placement_valid CHECK ((placement = ANY (ARRAY['legacy'::text, 'feed_slot_1'::text, 'feed_slot_2'::text, 'marketplace_for_sale'::text, 'marketplace_auction'::text]))),
    CONSTRAINT promotion_qualified_impressions_qvi_evidence_valid CHECK (((surface = 'legacy'::text) OR ((((surface = 'feed'::text) AND (placement = ANY (ARRAY['feed_slot_1'::text, 'feed_slot_2'::text]))) OR ((surface = 'marketplace'::text) AND (placement = ANY (ARRAY['marketplace_for_sale'::text, 'marketplace_auction'::text])))) AND (evidence_id IS NOT NULL) AND (min_visible_fraction IS NOT NULL) AND (min_visible_fraction >= (0.5)::double precision) AND (min_visible_fraction <= (1.0)::double precision) AND (continuous_ms IS NOT NULL) AND (continuous_ms >= 1000) AND (sample_count IS NOT NULL) AND (sample_count >= 2)))),
    CONSTRAINT promotion_qualified_impressions_sequence_positive CHECK ((sequence_n > 0)),
    CONSTRAINT promotion_qualified_impressions_surface_valid CHECK ((surface = ANY (ARRAY['legacy'::text, 'feed'::text, 'marketplace'::text])))
);
CREATE TABLE public.push_retry_queue (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    notification_id uuid NOT NULL,
    recipient_id uuid NOT NULL,
    fcm_token text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    max_attempts integer DEFAULT 10 NOT NULL,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone DEFAULT (now() + '24:00:00'::interval) NOT NULL,
    title text DEFAULT ''::text NOT NULL,
    body text DEFAULT ''::text NOT NULL,
    data jsonb DEFAULT '{}'::jsonb NOT NULL,
    last_error text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    provider_message_id text,
    last_attempt_at timestamp with time zone,
    token_deactivation_pending boolean DEFAULT false NOT NULL,
    token_deactivation_attempts integer DEFAULT 0 NOT NULL,
    token_deactivation_next_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT push_retry_queue_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'processing'::text, 'provider_accepted'::text, 'retry_pending'::text, 'permanently_failed'::text])))
);
CREATE TABLE public.reconciliation_results (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    checked_at timestamp with time zone NOT NULL,
    total_accounts integer DEFAULT 0 NOT NULL,
    mismatched_accounts integer DEFAULT 0 NOT NULL,
    severity text NOT NULL,
    details jsonb DEFAULT '{}'::jsonb NOT NULL,
    action_taken text DEFAULT ''::text NOT NULL,
    auto_repaired boolean DEFAULT false NOT NULL,
    double_check_passed boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.refund_evidence (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    refund_id uuid NOT NULL,
    media_url text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.refunds (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid NOT NULL,
    buyer_id uuid NOT NULL,
    seller_id uuid NOT NULL,
    reason public.refund_reason_enum NOT NULL,
    description text,
    evidence_urls text[] DEFAULT ARRAY[]::text[] NOT NULL,
    status public.refund_status_enum DEFAULT 'pending_seller_review'::public.refund_status_enum NOT NULL,
    requested_amount bigint NOT NULL,
    seller_approved_percent integer,
    seller_approved_amount bigint,
    seller_notes text,
    seller_reviewed_at timestamp with time zone,
    admin_approved_percent integer,
    admin_approved_amount bigint,
    admin_notes text,
    reviewed_by uuid,
    admin_reviewed_at timestamp with time zone,
    final_refund_amount bigint,
    opened_at timestamp with time zone DEFAULT now() NOT NULL,
    approved_at timestamp with time zone,
    rejected_at timestamp with time zone,
    refunded_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    gateway_refund_id text,
    gateway_status text DEFAULT 'unsubmitted'::text NOT NULL,
    gateway_attempts integer DEFAULT 0 NOT NULL,
    last_gateway_error text,
    gateway_idempotency_key text,
    gateway_requested_at timestamp with time zone,
    gateway_acknowledged_at timestamp with time zone,
    request_idempotency_key text,
    refunded_product_amount bigint,
    refunded_shipping_amount bigint,
    CONSTRAINT refunds_admin_approved_amount_check CHECK ((admin_approved_amount >= 0)),
    CONSTRAINT refunds_admin_approved_percent_check CHECK (((admin_approved_percent >= 0) AND (admin_approved_percent <= 100))),
    CONSTRAINT refunds_final_refund_amount_check CHECK ((final_refund_amount >= 0)),
    CONSTRAINT refunds_gateway_attempts_nonneg_check CHECK ((gateway_attempts >= 0)),
    CONSTRAINT refunds_gateway_status_check CHECK ((gateway_status = ANY (ARRAY['unsubmitted'::text, 'pending'::text, 'succeeded'::text, 'failed'::text]))),
    CONSTRAINT refunds_requested_amount_check CHECK ((requested_amount > 0)),
    CONSTRAINT refunds_reviewed_by_not_system_caller CHECK (((reviewed_by IS NULL) OR (reviewed_by <> '00000000-0000-0000-0000-000000000001'::uuid))),
    CONSTRAINT refunds_seller_approved_amount_check CHECK ((seller_approved_amount >= 0)),
    CONSTRAINT refunds_seller_approved_percent_check CHECK (((seller_approved_percent >= 0) AND (seller_approved_percent <= 100)))
);
CREATE TABLE public.reports (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    reporter_id uuid NOT NULL,
    subject_type public.moderation_target_type_enum NOT NULL,
    subject_id uuid NOT NULL,
    reason_code public.report_reason_code_enum NOT NULL,
    reason_note text,
    evidence_snapshot jsonb,
    case_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.resolution_case_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    case_id uuid NOT NULL,
    actor_id uuid,
    actor_role text NOT NULL,
    event_type text NOT NULL,
    from_status text,
    to_status text,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.resolution_cases (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid NOT NULL,
    buyer_id uuid NOT NULL,
    seller_id uuid NOT NULL,
    status text DEFAULT 'awaiting_seller'::text NOT NULL,
    settlement_status text DEFAULT 'none'::text NOT NULL,
    reason_code text NOT NULL,
    description text,
    evidence_urls text[] DEFAULT ARRAY[]::text[] NOT NULL,
    requested_amount bigint NOT NULL,
    approved_amount bigint,
    seller_response_deadline timestamp with time zone,
    seller_responded_at timestamp with time zone,
    seller_decision text,
    seller_notes text,
    seller_evidence_urls text[] DEFAULT ARRAY[]::text[] NOT NULL,
    admin_decision text,
    admin_decision_amount bigint,
    admin_notes text,
    decided_by uuid,
    decided_at timestamp with time zone,
    refund_id uuid,
    opened_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    closed_at timestamp with time zone,
    CONSTRAINT resolution_cases_admin_decision_amount_check CHECK (((admin_decision_amount IS NULL) OR (admin_decision_amount >= 0))),
    CONSTRAINT resolution_cases_admin_decision_check CHECK (((admin_decision IS NULL) OR (admin_decision = ANY (ARRAY['full_refund'::text, 'product_price_refund'::text, 'release'::text])))),
    CONSTRAINT resolution_cases_approved_amount_check CHECK (((approved_amount IS NULL) OR (approved_amount >= 0))),
    CONSTRAINT resolution_cases_reason_code_check CHECK ((reason_code = ANY (ARRAY['item_not_received'::text, 'item_not_as_described'::text, 'item_damaged'::text, 'defective_item'::text, 'wrong_item'::text, 'incomplete_item'::text, 'delivery_delay'::text, 'other'::text]))),
    CONSTRAINT resolution_cases_requested_amount_check CHECK ((requested_amount > 0)),
    CONSTRAINT resolution_cases_seller_decision_check CHECK (((seller_decision IS NULL) OR (seller_decision = ANY (ARRAY['accepted'::text, 'rejected'::text])))),
    CONSTRAINT resolution_cases_settlement_status_check CHECK ((settlement_status = ANY (ARRAY['none'::text, 'pending'::text, 'succeeded'::text, 'failed'::text]))),
    CONSTRAINT resolution_cases_status_check CHECK ((status = ANY (ARRAY['awaiting_seller'::text, 'admin_review'::text, 'resolved_refund'::text, 'resolved_product_refund'::text, 'resolved_release'::text])))
);
CREATE TABLE public.saved_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    target_type text NOT NULL,
    target_id uuid NOT NULL,
    intent_type text NOT NULL,
    seller_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT saved_items_intent_type_check CHECK ((intent_type = ANY (ARRAY['bookmark'::text, 'watch'::text]))),
    CONSTRAINT saved_items_target_type_check CHECK ((target_type = ANY (ARRAY['for_sale'::text, 'auction'::text])))
);
CREATE TABLE public.search_history (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    query text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.seller_monthly_metrics (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    seller_id uuid NOT NULL,
    year integer NOT NULL,
    month integer NOT NULL,
    total_items_sold integer DEFAULT 0 NOT NULL,
    average_rating numeric DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    fulfilled_count integer DEFAULT 0 NOT NULL,
    cancelled_timeout_count integer DEFAULT 0 NOT NULL
);
CREATE TABLE public.seller_profiles (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    store_name text NOT NULL,
    tier public.seller_tier_enum DEFAULT 'basic'::public.seller_tier_enum NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    store_image_url text,
    store_image_updated_at timestamp with time zone,
    store_image_version bigint DEFAULT 0 NOT NULL,
    store_image_cleanup_claim text,
    store_image_cleanup_claim_at timestamp with time zone,
    CONSTRAINT seller_profiles_store_name_non_empty_chk CHECK ((btrim(store_name) <> ''::text))
);
CREATE TABLE public.seller_reputation_state (
    seller_id uuid NOT NULL,
    window_days integer DEFAULT 90 NOT NULL,
    window_start timestamp with time zone NOT NULL,
    window_end timestamp with time zone NOT NULL,
    rolling_completed_orders integer DEFAULT 0 NOT NULL,
    rolling_cancelled_timeout integer DEFAULT 0 NOT NULL,
    rolling_rating_average numeric(5,2) DEFAULT 0.00 NOT NULL,
    rolling_rating_count integer DEFAULT 0 NOT NULL,
    rolling_dispute_loss_count integer DEFAULT 0 NOT NULL,
    rolling_fulfillment_rate numeric(5,4) DEFAULT 0.0000 NOT NULL,
    current_tier text DEFAULT 'basic'::text NOT NULL,
    tier_last_evaluated_at timestamp with time zone,
    reputation_updated_at timestamp with time zone NOT NULL
);
CREATE TABLE public.seller_subscription_configs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    yearly_fee_rupiah bigint NOT NULL,
    duration_days integer NOT NULL,
    renewal_reminder_days integer NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT seller_subscription_configs_duration_days_check CHECK ((duration_days > 0)),
    CONSTRAINT seller_subscription_configs_renewal_reminder_days_check CHECK (((renewal_reminder_days >= 0) AND (renewal_reminder_days < duration_days))),
    CONSTRAINT seller_subscription_configs_yearly_fee_rupiah_check CHECK ((yearly_fee_rupiah > 0))
);
CREATE TABLE public.seller_subscriptions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    status public.subscription_status_enum NOT NULL,
    started_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    duration_days integer NOT NULL,
    amount_paid bigint NOT NULL,
    currency text DEFAULT 'IDR'::text NOT NULL,
    payment_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT seller_subscriptions_amount_paid_check CHECK ((amount_paid >= 0)),
    CONSTRAINT seller_subscriptions_check CHECK ((started_at < expires_at)),
    CONSTRAINT seller_subscriptions_currency_check CHECK ((currency = 'IDR'::text)),
    CONSTRAINT seller_subscriptions_duration_days_check CHECK ((duration_days > 0))
);
CREATE TABLE public.shipping_city_overrides (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    shipping_coverage_id uuid NOT NULL,
    city_code text NOT NULL,
    city_name text DEFAULT ''::text NOT NULL,
    is_available boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    rate bigint,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.shipping_coverages (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    shipping_option_id uuid NOT NULL,
    province_code text NOT NULL,
    province_name text DEFAULT ''::text NOT NULL,
    province_rate bigint DEFAULT 0 NOT NULL,
    is_available boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT shipping_coverages_province_rate_check CHECK ((province_rate >= 0))
);
CREATE TABLE public.shipping_options (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    seller_id uuid NOT NULL,
    name text NOT NULL,
    transport_type public.shipping_transport_type_enum NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    internal_purpose text DEFAULT ''::text NOT NULL
);
CREATE TABLE public.shipping_quotes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    chat_id uuid NOT NULL,
    seller_id uuid NOT NULL,
    buyer_id uuid NOT NULL,
    cost bigint NOT NULL,
    note text,
    status public.shipping_quote_status_enum DEFAULT 'ACTIVE'::public.shipping_quote_status_enum NOT NULL,
    destination_city_id text,
    destination_province_id text,
    used_at timestamp with time zone,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    reactivation_count integer DEFAULT 0 NOT NULL,
    max_reuse integer DEFAULT 2 NOT NULL,
    product_id uuid NOT NULL,
    source_type public.sale_surface_type_enum NOT NULL,
    source_id uuid NOT NULL,
    superseded_at timestamp with time zone,
    superseded_by_id uuid,
    transport_type public.shipping_transport_type_enum NOT NULL,
    courier_name text NOT NULL,
    destination_province_name text,
    destination_city_name text,
    CONSTRAINT shipping_quotes_active_used_at_check CHECK (((status <> 'ACTIVE'::public.shipping_quote_status_enum) OR (used_at IS NULL))),
    CONSTRAINT shipping_quotes_cost_check CHECK ((cost >= 0)),
    CONSTRAINT shipping_quotes_max_reuse_nonnegative_check CHECK ((max_reuse >= 0)),
    CONSTRAINT shipping_quotes_reactivation_count_nonnegative_check CHECK ((reactivation_count >= 0)),
    CONSTRAINT shipping_quotes_reactivation_count_within_reuse_check CHECK ((reactivation_count <= max_reuse)),
    CONSTRAINT shipping_quotes_used_used_at_check CHECK (((status <> 'USED'::public.shipping_quote_status_enum) OR (used_at IS NOT NULL)))
);
CREATE TABLE public.support_greeting_templates (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tone text NOT NULL,
    locale text DEFAULT 'id'::text NOT NULL,
    body text NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT support_greeting_templates_body_check CHECK ((btrim(body) <> ''::text)),
    CONSTRAINT support_greeting_templates_tone_check CHECK ((tone = ANY (ARRAY['friendly'::text, 'professional'::text, 'casual'::text])))
);
CREATE TABLE public.support_quick_replies (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    category text NOT NULL,
    locale text DEFAULT 'id'::text NOT NULL,
    body text NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT support_quick_replies_body_check CHECK ((btrim(body) <> ''::text)),
    CONSTRAINT support_quick_replies_category_check CHECK ((category = ANY (ARRAY['acknowledgment'::text, 'checking_order'::text, 'checking_payment'::text, 'resolved'::text, 'follow_up'::text, 'closing'::text, 'escalation'::text])))
);
CREATE TABLE public.support_ticket_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    ticket_id uuid NOT NULL,
    event_type text NOT NULL,
    actor_id uuid,
    old_status public.ticket_status_enum,
    new_status public.ticket_status_enum,
    notes text,
    metadata jsonb,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.support_tickets (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    chat_room_id uuid NOT NULL,
    category public.ticket_category_enum NOT NULL,
    priority public.ticket_priority_enum DEFAULT 'medium'::public.ticket_priority_enum NOT NULL,
    status public.ticket_status_enum DEFAULT 'open'::public.ticket_status_enum NOT NULL,
    escalation public.ticket_escalation_enum DEFAULT 'none'::public.ticket_escalation_enum NOT NULL,
    linked_order_id uuid,
    assigned_admin_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    assigned_at timestamp with time zone,
    resolved_at timestamp with time zone,
    closed_at timestamp with time zone,
    resolution_notes text,
    close_reason text,
    metadata jsonb,
    subject text,
    description text
);
CREATE TABLE public.system_alerts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    alert_type text NOT NULL,
    severity text NOT NULL,
    entity_type text NOT NULL,
    entity_id uuid NOT NULL,
    message text NOT NULL,
    metadata_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    resolved_at timestamp with time zone,
    resolved_by uuid,
    group_key text,
    dedup_key text DEFAULT ''::text NOT NULL,
    dedup_window integer,
    CONSTRAINT system_alerts_severity_check CHECK ((severity = ANY (ARRAY['info'::text, 'warning'::text, 'low'::text, 'medium'::text, 'high'::text, 'critical'::text]))),
    CONSTRAINT system_alerts_status_check CHECK ((status = ANY (ARRAY['active'::text, 'open'::text, 'acknowledged'::text, 'resolved'::text, 'false_positive'::text])))
);
CREATE TABLE public.terms_acceptances (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    doc_type text DEFAULT 'terms'::text NOT NULL,
    doc_version text NOT NULL,
    accepted_at timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT terms_acceptances_doc_type_check CHECK ((doc_type = 'terms'::text)),
    CONSTRAINT terms_acceptances_version_check CHECK (((doc_version <> ''::text) AND (length(doc_version) <= 64)))
);
CREATE TABLE public.user_blocks (
    blocker_id uuid NOT NULL,
    blocked_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_blocks_check CHECK ((blocker_id <> blocked_id))
);
CREATE TABLE public.user_capabilities (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    capability text NOT NULL,
    resource_id uuid,
    granted_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone,
    granted_by uuid,
    revoked_at timestamp with time zone
);
CREATE TABLE public.user_follows (
    follower_id uuid NOT NULL,
    following_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_follows_check CHECK ((follower_id <> following_id))
);
CREATE TABLE public.user_mutes (
    muter_id uuid NOT NULL,
    muted_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_mutes_check CHECK ((muter_id <> muted_id))
);
CREATE TABLE public.user_presence (
    user_id uuid NOT NULL,
    last_seen_at timestamp with time zone,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);
CREATE TABLE public.user_profiles (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    username text,
    bio text,
    avatar_url text,
    date_of_birth date,
    gender text,
    city text,
    province text,
    preferred_lang text,
    last_active_at timestamp with time zone,
    followers_count integer DEFAULT 0 NOT NULL,
    following_count integer DEFAULT 0 NOT NULL,
    is_verified boolean DEFAULT false NOT NULL,
    social_media jsonb,
    privacy jsonb,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cover_photo_url text,
    cover_photo_updated_at timestamp with time zone,
    locale_version bigint DEFAULT 0 NOT NULL
);
CREATE TABLE public.user_verifications (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    status public.seller_verification_status_enum DEFAULT 'not_submitted'::public.seller_verification_status_enum NOT NULL,
    full_name text NOT NULL,
    submitted_at timestamp with time zone,
    reviewed_at timestamp with time zone,
    reviewed_by uuid,
    reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    national_id_ciphertext bytea,
    national_id_nonce bytea,
    national_id_fingerprint text,
    national_id_last4 text,
    nik_verified_at timestamp with time zone,
    CONSTRAINT user_verifications_full_name_check CHECK (((char_length(full_name) >= 1) AND (char_length(full_name) <= 100) AND (full_name !~ '^[[:space:]]'::text) AND (full_name !~ '[[:space:]]$'::text))),
    CONSTRAINT user_verifications_national_id_cipher_pair_check CHECK ((((national_id_ciphertext IS NULL) AND (national_id_nonce IS NULL)) OR ((national_id_ciphertext IS NOT NULL) AND (national_id_nonce IS NOT NULL)))),
    CONSTRAINT user_verifications_national_id_last4_check CHECK (((national_id_last4 IS NULL) OR (national_id_last4 ~ '^[0-9]{4}$'::text)))
);
COMMENT ON TABLE public.user_verifications IS 'Global user KYC lifecycle. One row per user; status is the single verified authority.';
COMMENT ON COLUMN public.user_verifications.user_id IS 'Global KYC owner: users.id.';
COMMENT ON COLUMN public.user_verifications.full_name IS 'Canonical legal identity name from KTP. Required, trimmed, 1-100 characters; frozen after approval.';
COMMENT ON COLUMN public.user_verifications.national_id_ciphertext IS 'AES-256-GCM ciphertext of the NIK. NULL for grandfathered approved rows and unsanctioned submissions.';
COMMENT ON COLUMN public.user_verifications.national_id_nonce IS 'AES-GCM nonce paired with national_id_ciphertext.';
COMMENT ON COLUMN public.user_verifications.national_id_fingerprint IS 'HMAC-SHA256 keyed fingerprint used for duplicate detection before approval.';
COMMENT ON COLUMN public.user_verifications.national_id_last4 IS 'Last four NIK digits for admin display only.';
COMMENT ON COLUMN public.user_verifications.nik_verified_at IS 'Set only when approval binds the fingerprint. Never cleared by suspension/revocation.';
CREATE TABLE public.user_warnings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    issued_by uuid NOT NULL,
    level text NOT NULL,
    reason text NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    revoked_at timestamp with time zone,
    revoked_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone,
    decision_id uuid,
    CONSTRAINT user_warnings_decision_id_required CHECK ((decision_id IS NOT NULL)),
    CONSTRAINT user_warnings_level_check CHECK ((level = ANY (ARRAY['info'::text, 'warning'::text, 'severe'::text])))
);
CREATE TABLE public.users (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    firebase_uid text,
    email text NOT NULL,
    phone_number text,
    phone_verified boolean DEFAULT false NOT NULL,
    account_status public.user_account_status_enum DEFAULT 'active'::public.user_account_status_enum NOT NULL,
    email_verified_at timestamp with time zone,
    phone_verified_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    role text DEFAULT 'user'::text NOT NULL,
    search_rev bigint DEFAULT 0 NOT NULL,
    CONSTRAINT chk_user_role_valid CHECK ((role = ANY (ARRAY['user'::text, 'admin'::text]))),
    CONSTRAINT users_reserved_system_caller_id CHECK ((id <> '00000000-0000-0000-0000-000000000001'::uuid))
);
CREATE TABLE public.varieties (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    slug text NOT NULL,
    display_name text NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT varieties_display_name_not_empty CHECK ((display_name <> ''::text)),
    CONSTRAINT varieties_slug_not_empty CHECK ((slug <> ''::text))
);
CREATE TABLE public.verification_documents (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    document_type public.document_type_enum NOT NULL,
    document_name text NOT NULL,
    submitted_at timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    storage_key text
);
CREATE TABLE public.verified_nik_bindings (
    fingerprint text NOT NULL,
    user_id uuid NOT NULL,
    verified_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT verified_nik_bindings_fingerprint_check CHECK ((fingerprint ~ '^[0-9a-f]{64}$'::text))
);
COMMENT ON TABLE public.verified_nik_bindings IS 'Permanent one-NIK-one-verified-account binding ledger. No users FK: deleting an account must not release the NIK.';
COMMENT ON COLUMN public.verified_nik_bindings.user_id IS 'Original verified users.id. Deliberately not a foreign key so deletion cannot release the fingerprint.';
CREATE TABLE public.withdrawals (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    amount bigint NOT NULL,
    status public.withdrawal_status_enum DEFAULT 'REQUESTED'::public.withdrawal_status_enum NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    seller_id uuid NOT NULL,
    bank_account_id uuid NOT NULL,
    idempotency_key text DEFAULT ''::text NOT NULL,
    bank_name_snapshot text DEFAULT ''::text NOT NULL,
    bank_code_snapshot text DEFAULT ''::text NOT NULL,
    account_number_snapshot text DEFAULT ''::text NOT NULL,
    account_holder_snapshot text DEFAULT ''::text NOT NULL,
    external_reference_id text DEFAULT ''::text NOT NULL,
    gateway_response text DEFAULT ''::text NOT NULL,
    failure_reason text DEFAULT ''::text NOT NULL,
    submitted_at bigint DEFAULT 0 NOT NULL,
    settled_at bigint DEFAULT 0 NOT NULL,
    retry_count integer DEFAULT 0 NOT NULL,
    fee_amount bigint DEFAULT 0 NOT NULL,
    gateway_reference_no text DEFAULT ''::text NOT NULL,
    CONSTRAINT chk_withdrawals_fee_non_negative CHECK ((fee_amount >= 0)),
    CONSTRAINT chk_withdrawals_net_payout_minimum CHECK (((amount - fee_amount) >= 10000)),
    CONSTRAINT withdrawals_amount_check CHECK ((amount > 0))
);
COMMENT ON COLUMN public.withdrawals.seller_id IS 'Withdrawal owner (users.id); matches bank_account_id owner through composite FK.';
COMMENT ON COLUMN public.withdrawals.bank_account_id IS 'Canonical bank account selected at request time; snapshot columns remain immutable payout/history evidence.';
ALTER TABLE ONLY public.addresses
    ADD CONSTRAINT addresses_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.appeals
    ADD CONSTRAINT appeals_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.auction_bids
    ADD CONSTRAINT auction_bids_auction_id_bidder_id_idempotency_key_key UNIQUE (auction_id, bidder_id, idempotency_key);
ALTER TABLE ONLY public.auction_bids
    ADD CONSTRAINT auction_bids_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.auctions
    ADD CONSTRAINT auctions_order_id_key UNIQUE (order_id);
ALTER TABLE ONLY public.auctions
    ADD CONSTRAINT auctions_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.audit_records
    ADD CONSTRAINT audit_records_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.auth_refresh_sessions
    ADD CONSTRAINT auth_refresh_sessions_jti_unique UNIQUE (jti);
ALTER TABLE ONLY public.auth_refresh_sessions
    ADD CONSTRAINT auth_refresh_sessions_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.auth_refresh_sessions
    ADD CONSTRAINT auth_refresh_sessions_token_hash_unique UNIQUE (token_hash);
ALTER TABLE ONLY public.bank_accounts
    ADD CONSTRAINT bank_accounts_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.bank_accounts
    ADD CONSTRAINT bank_accounts_user_id_id_key UNIQUE (user_id, id);
ALTER TABLE ONLY public.billing_transactions
    ADD CONSTRAINT billing_transactions_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.block_episodes
    ADD CONSTRAINT block_episodes_pkey PRIMARY KEY (user_a, user_b);
ALTER TABLE ONLY public.block_follow_snapshots
    ADD CONSTRAINT block_follow_snapshots_pkey PRIMARY KEY (user_a, user_b, follower_id, following_id);
ALTER TABLE ONLY public.canonical_geographies
    ADD CONSTRAINT canonical_geographies_pkey PRIMARY KEY (code);
ALTER TABLE ONLY public.canonical_promotion_delivery_events
    ADD CONSTRAINT canonical_promotion_delivery_events_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.cases
    ADD CONSTRAINT cases_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.chat_media_assets
    ADD CONSTRAINT chat_media_assets_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.chat_message_media_assets
    ADD CONSTRAINT chat_message_media_assets_pkey PRIMARY KEY (message_id, media_asset_id);
ALTER TABLE ONLY public.chat_message_resource_occurrences
    ADD CONSTRAINT chat_message_resource_occurrences_pkey PRIMARY KEY (message_id);
ALTER TABLE ONLY public.chat_messages
    ADD CONSTRAINT chat_messages_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.chat_messages
    ADD CONSTRAINT chat_messages_sender_idempotency_key UNIQUE (sender_id, idempotency_key);
ALTER TABLE ONLY public.chat_read_states
    ADD CONSTRAINT chat_read_states_pkey PRIMARY KEY (room_id, user_id);
ALTER TABLE ONLY public.chat_rooms
    ADD CONSTRAINT chat_rooms_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.comment_commerce_references
    ADD CONSTRAINT comment_commerce_references_pkey PRIMARY KEY (comment_id);
ALTER TABLE ONLY public.comment_likes
    ADD CONSTRAINT comment_likes_pkey PRIMARY KEY (comment_id, user_id);
ALTER TABLE ONLY public.comment_media
    ADD CONSTRAINT comment_media_comment_id_position_key UNIQUE (comment_id, "position");
ALTER TABLE ONLY public.comment_media
    ADD CONSTRAINT comment_media_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.comments
    ADD CONSTRAINT comments_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.commerce_restrictions
    ADD CONSTRAINT commerce_restrictions_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.commerce_restrictions
    ADD CONSTRAINT commerce_restrictions_user_id_key UNIQUE (user_id);
ALTER TABLE ONLY public.commerce_violations
    ADD CONSTRAINT commerce_violations_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.configs
    ADD CONSTRAINT configs_pkey PRIMARY KEY (key);
ALTER TABLE ONLY public.decisions
    ADD CONSTRAINT decisions_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.discount_usages
    ADD CONSTRAINT discount_usages_discount_id_user_id_order_id_key UNIQUE (discount_id, user_id, order_id);
ALTER TABLE ONLY public.discount_usages
    ADD CONSTRAINT discount_usages_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.discount_usages
    ADD CONSTRAINT discount_usages_user_order_unique UNIQUE (user_id, order_id);
ALTER TABLE ONLY public.discounts
    ADD CONSTRAINT discounts_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.enforcements
    ADD CONSTRAINT enforcements_decision_target_unique UNIQUE (decision_id, target_type, target_id);
ALTER TABLE ONLY public.enforcements
    ADD CONSTRAINT enforcements_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.escrows
    ADD CONSTRAINT escrows_order_id_key UNIQUE (order_id);
ALTER TABLE ONLY public.escrows
    ADD CONSTRAINT escrows_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.external_product_media
    ADD CONSTRAINT external_product_media_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.external_product_review_history
    ADD CONSTRAINT external_product_review_history_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.external_products
    ADD CONSTRAINT external_products_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.fcm_tokens
    ADD CONSTRAINT fcm_tokens_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.financial_accounts
    ADD CONSTRAINT financial_accounts_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.for_sales
    ADD CONSTRAINT for_sales_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.idempotency_records
    ADD CONSTRAINT idempotency_records_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.orders
    ADD CONSTRAINT idx_orders_negotiation_id_unique UNIQUE (negotiation_id);
ALTER TABLE ONLY public.ledger_entries
    ADD CONSTRAINT ledger_entries_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.ledger_transactions
    ADD CONSTRAINT ledger_transactions_idempotency_key_key UNIQUE (idempotency_key);
ALTER TABLE ONLY public.ledger_transactions
    ADD CONSTRAINT ledger_transactions_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.media_staging
    ADD CONSTRAINT media_staging_pkey PRIMARY KEY (storage_key);
ALTER TABLE ONLY public.mention_occurrences
    ADD CONSTRAINT mention_occurrences_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.negotiation_price_history
    ADD CONSTRAINT negotiation_price_history_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.negotiation_sessions
    ADD CONSTRAINT negotiation_sessions_order_id_key UNIQUE (order_id);
ALTER TABLE ONLY public.negotiation_sessions
    ADD CONSTRAINT negotiation_sessions_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.notification_delivery_log
    ADD CONSTRAINT notification_delivery_log_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.order_items
    ADD CONSTRAINT order_items_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.order_overdue_reminders
    ADD CONSTRAINT order_overdue_reminders_order_id_tier_key UNIQUE (order_id, tier);
ALTER TABLE ONLY public.order_overdue_reminders
    ADD CONSTRAINT order_overdue_reminders_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.order_ratings
    ADD CONSTRAINT order_ratings_order_id_key UNIQUE (order_id);
ALTER TABLE ONLY public.order_ratings
    ADD CONSTRAINT order_ratings_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.order_shipping_proofs
    ADD CONSTRAINT order_shipping_proofs_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.order_summaries
    ADD CONSTRAINT order_summaries_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.orders
    ADD CONSTRAINT orders_order_number_key UNIQUE (order_number);
ALTER TABLE ONLY public.orders
    ADD CONSTRAINT orders_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.outbox_archive
    ADD CONSTRAINT outbox_archive_idempotency_key_key UNIQUE (idempotency_key);
ALTER TABLE ONLY public.outbox_archive
    ADD CONSTRAINT outbox_archive_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.outbox_consumer_inbox
    ADD CONSTRAINT outbox_consumer_inbox_pkey PRIMARY KEY (consumer_name, event_id);
ALTER TABLE ONLY public.outbox
    ADD CONSTRAINT outbox_idempotency_key_key UNIQUE (idempotency_key);
ALTER TABLE ONLY public.outbox
    ADD CONSTRAINT outbox_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.payment_attempts
    ADD CONSTRAINT payment_attempts_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.payment_methods
    ADD CONSTRAINT payment_methods_pkey PRIMARY KEY (method_code);
ALTER TABLE ONLY public.payment_webhook_events
    ADD CONSTRAINT payment_webhook_events_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.payments
    ADD CONSTRAINT payments_midtrans_order_id_key UNIQUE (midtrans_order_id);
ALTER TABLE ONLY public.payments
    ADD CONSTRAINT payments_payment_number_key UNIQUE (payment_number);
ALTER TABLE ONLY public.payments
    ADD CONSTRAINT payments_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.platform_configs
    ADD CONSTRAINT platform_configs_pkey PRIMARY KEY (key);
ALTER TABLE ONLY public.post_hashtags
    ADD CONSTRAINT post_hashtags_pkey PRIMARY KEY (post_id, hashtag);
ALTER TABLE ONLY public.post_likes
    ADD CONSTRAINT post_likes_pkey PRIMARY KEY (post_id, user_id);
ALTER TABLE ONLY public.post_media
    ADD CONSTRAINT post_media_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.post_resource_occurrences
    ADD CONSTRAINT post_resource_occurrences_pkey PRIMARY KEY (post_id);
ALTER TABLE ONLY public.post_tagged_users
    ADD CONSTRAINT post_tagged_users_pkey PRIMARY KEY (post_id, user_id);
ALTER TABLE ONLY public.post_tagged_users
    ADD CONSTRAINT post_tagged_users_position_unique UNIQUE (post_id, "position");
ALTER TABLE ONLY public.posts
    ADD CONSTRAINT posts_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.pricing_tokens
    ADD CONSTRAINT pricing_tokens_pkey1 PRIMARY KEY (id);
ALTER TABLE ONLY public.pricing_tokens
    ADD CONSTRAINT pricing_tokens_token_key UNIQUE (token);
ALTER TABLE ONLY public.product_shipping_options
    ADD CONSTRAINT product_shipping_options_pkey PRIMARY KEY (product_id, shipping_option_id);
ALTER TABLE ONLY public.product_view_events
    ADD CONSTRAINT product_view_events_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.products
    ADD CONSTRAINT products_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.projection_tracker
    ADD CONSTRAINT projection_tracker_pkey PRIMARY KEY (outbox_event_id);
ALTER TABLE ONLY public.promotion_contract_creative_media
    ADD CONSTRAINT promotion_contract_creative_media_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.promotion_contract_creatives
    ADD CONSTRAINT promotion_contract_creatives_contract_id_key UNIQUE (contract_id);
ALTER TABLE ONLY public.promotion_contract_creatives
    ADD CONSTRAINT promotion_contract_creatives_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.promotion_contract_geographies
    ADD CONSTRAINT promotion_contract_geographies_pkey PRIMARY KEY (contract_id, city_id);
ALTER TABLE ONLY public.promotion_contract_review_history
    ADD CONSTRAINT promotion_contract_review_history_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.promotion_contract_targets
    ADD CONSTRAINT promotion_contract_targets_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.promotion_contract_targets
    ADD CONSTRAINT promotion_contract_targets_unique_position UNIQUE (contract_id, "position");
ALTER TABLE ONLY public.promotion_contract_targets
    ADD CONSTRAINT promotion_contract_targets_unique_target UNIQUE (contract_id, target_id);
ALTER TABLE ONLY public.promotion_contracts
    ADD CONSTRAINT promotion_contracts_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.promotion_creative_media_assets
    ADD CONSTRAINT promotion_creative_media_assets_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.promotion_creative_media_assets
    ADD CONSTRAINT promotion_creative_media_assets_storage_key_key UNIQUE (storage_key);
ALTER TABLE ONLY public.promotion_cutover_freeze
    ADD CONSTRAINT promotion_cutover_freeze_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.promotion_delivery_tickets
    ADD CONSTRAINT promotion_delivery_tickets_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.promotion_qualified_impressions
    ADD CONSTRAINT promotion_qualified_impressions_contract_sequence_unique UNIQUE (contract_id, sequence_n);
ALTER TABLE ONLY public.promotion_qualified_impressions
    ADD CONSTRAINT promotion_qualified_impressions_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.promotion_qualified_impressions
    ADD CONSTRAINT promotion_qualified_impressions_ticket_unique UNIQUE (ticket_id);
ALTER TABLE ONLY public.push_retry_queue
    ADD CONSTRAINT push_retry_queue_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.reconciliation_results
    ADD CONSTRAINT reconciliation_results_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.refund_evidence
    ADD CONSTRAINT refund_evidence_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.refunds
    ADD CONSTRAINT refunds_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.reports
    ADD CONSTRAINT reports_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.resolution_case_events
    ADD CONSTRAINT resolution_case_events_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.resolution_cases
    ADD CONSTRAINT resolution_cases_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.saved_items
    ADD CONSTRAINT saved_items_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.search_history
    ADD CONSTRAINT search_history_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.seller_monthly_metrics
    ADD CONSTRAINT seller_monthly_metrics_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.seller_profiles
    ADD CONSTRAINT seller_profiles_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.seller_profiles
    ADD CONSTRAINT seller_profiles_user_id_key UNIQUE (user_id);
ALTER TABLE ONLY public.seller_reputation_state
    ADD CONSTRAINT seller_reputation_state_pkey PRIMARY KEY (seller_id);
ALTER TABLE ONLY public.seller_subscription_configs
    ADD CONSTRAINT seller_subscription_configs_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.seller_subscriptions
    ADD CONSTRAINT seller_subscriptions_no_overlapping_entitlements EXCLUDE USING gist (user_id WITH =, tstzrange(started_at, expires_at, '[)'::text) WITH &&) WHERE ((status = 'active'::public.subscription_status_enum));
ALTER TABLE ONLY public.seller_subscriptions
    ADD CONSTRAINT seller_subscriptions_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.shipping_city_overrides
    ADD CONSTRAINT shipping_city_overrides_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.shipping_coverages
    ADD CONSTRAINT shipping_coverages_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.shipping_options
    ADD CONSTRAINT shipping_options_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.shipping_quotes
    ADD CONSTRAINT shipping_quotes_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.support_greeting_templates
    ADD CONSTRAINT support_greeting_templates_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.support_quick_replies
    ADD CONSTRAINT support_quick_replies_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.support_ticket_events
    ADD CONSTRAINT support_ticket_events_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.support_tickets
    ADD CONSTRAINT support_tickets_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.system_alerts
    ADD CONSTRAINT system_alerts_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.terms_acceptances
    ADD CONSTRAINT terms_acceptances_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.terms_acceptances
    ADD CONSTRAINT terms_acceptances_user_version_key UNIQUE (user_id, doc_type, doc_version);
ALTER TABLE ONLY public.seller_subscriptions
    ADD CONSTRAINT uq_seller_subscriptions_payment_id UNIQUE (payment_id);
ALTER TABLE ONLY public.user_blocks
    ADD CONSTRAINT user_blocks_pkey PRIMARY KEY (blocker_id, blocked_id);
ALTER TABLE ONLY public.user_capabilities
    ADD CONSTRAINT user_capabilities_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.user_capabilities
    ADD CONSTRAINT user_capabilities_user_id_capability_resource_id_key UNIQUE (user_id, capability, resource_id);
ALTER TABLE ONLY public.user_follows
    ADD CONSTRAINT user_follows_pkey PRIMARY KEY (follower_id, following_id);
ALTER TABLE ONLY public.user_mutes
    ADD CONSTRAINT user_mutes_pkey PRIMARY KEY (muter_id, muted_id);
ALTER TABLE ONLY public.user_presence
    ADD CONSTRAINT user_presence_pkey PRIMARY KEY (user_id);
ALTER TABLE ONLY public.user_profiles
    ADD CONSTRAINT user_profiles_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.user_profiles
    ADD CONSTRAINT user_profiles_user_id_key UNIQUE (user_id);
ALTER TABLE ONLY public.user_profiles
    ADD CONSTRAINT user_profiles_username_key UNIQUE (username);
ALTER TABLE ONLY public.user_verifications
    ADD CONSTRAINT user_verifications_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.user_verifications
    ADD CONSTRAINT user_verifications_user_id_key UNIQUE (user_id);
ALTER TABLE ONLY public.user_warnings
    ADD CONSTRAINT user_warnings_decision_unique UNIQUE (decision_id, user_id);
ALTER TABLE ONLY public.user_warnings
    ADD CONSTRAINT user_warnings_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_firebase_uid_key UNIQUE (firebase_uid);
ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.refunds
    ADD CONSTRAINT ux_refunds_one_per_order UNIQUE (order_id);
ALTER TABLE ONLY public.resolution_cases
    ADD CONSTRAINT ux_resolution_cases_one_per_order UNIQUE (order_id);
ALTER TABLE ONLY public.varieties
    ADD CONSTRAINT varieties_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.varieties
    ADD CONSTRAINT varieties_slug_unique UNIQUE (slug);
ALTER TABLE ONLY public.verification_documents
    ADD CONSTRAINT verification_documents_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.verified_nik_bindings
    ADD CONSTRAINT verified_nik_bindings_pkey PRIMARY KEY (fingerprint);
ALTER TABLE ONLY public.withdrawals
    ADD CONSTRAINT withdrawals_pkey PRIMARY KEY (id);
CREATE UNIQUE INDEX canonical_delivery_events_click_exposure_unique ON public.canonical_promotion_delivery_events USING btree (exposure_id) WHERE (event_type = 'click'::text);
CREATE INDEX canonical_delivery_events_contract_time_idx ON public.canonical_promotion_delivery_events USING btree (contract_id, server_occurred_at);
CREATE UNIQUE INDEX canonical_delivery_events_impression_exposure_unique ON public.canonical_promotion_delivery_events USING btree (exposure_id) WHERE (event_type = 'impression'::text);
CREATE UNIQUE INDEX canonical_delivery_events_included_exposure_unique ON public.canonical_promotion_delivery_events USING btree (exposure_id) WHERE (event_type = 'included'::text);
CREATE INDEX canonical_delivery_events_viewer_time_idx ON public.canonical_promotion_delivery_events USING btree (viewer_id, server_occurred_at);
CREATE UNIQUE INDEX chat_rooms_participant_pair_key ON public.chat_rooms USING btree (participant_a, participant_b, room_type) WHERE (room_type <> 'support'::public.chat_room_type_enum);
CREATE UNIQUE INDEX discounts_code_canonical_key ON public.discounts USING btree (code);
CREATE UNIQUE INDEX idempotency_records_idempotency_key_key ON public.idempotency_records USING btree (idempotency_key);
CREATE UNIQUE INDEX idx_active_payment_per_billing ON public.payments USING btree (reference_type, reference_id) WHERE ((status = ANY (ARRAY['pending'::public.payment_status_enum, 'capture'::public.payment_status_enum, 'challenge'::public.payment_status_enum])) AND (reference_type = 'billing'::text));
CREATE UNIQUE INDEX idx_active_payment_per_order ON public.payments USING btree (reference_type, reference_id) WHERE ((status = ANY (ARRAY['pending'::public.payment_status_enum, 'capture'::public.payment_status_enum, 'challenge'::public.payment_status_enum])) AND (reference_type = 'order'::text));
CREATE INDEX idx_addresses_is_primary ON public.addresses USING btree (user_id, is_primary) WHERE (is_primary = true);
CREATE UNIQUE INDEX idx_addresses_user_active_primary_unique ON public.addresses USING btree (user_id) WHERE ((is_primary = true) AND (is_available_for_checkout = true));
CREATE INDEX idx_addresses_user_id ON public.addresses USING btree (user_id);
CREATE INDEX idx_appeals_decision_id ON public.appeals USING btree (decision_id);
CREATE INDEX idx_auction_bids_auction_id ON public.auction_bids USING btree (auction_id, created_at DESC);
CREATE INDEX idx_auction_bids_bidder_id ON public.auction_bids USING btree (bidder_id);
CREATE INDEX idx_auctions_end_at ON public.auctions USING btree (end_at);
CREATE INDEX idx_auctions_product_id ON public.auctions USING btree (product_id);
CREATE INDEX idx_auctions_seller_id ON public.auctions USING btree (seller_id);
CREATE INDEX idx_auctions_start_at ON public.auctions USING btree (start_at);
CREATE INDEX idx_auctions_status ON public.auctions USING btree (status);
CREATE INDEX idx_audit_records_action ON public.audit_records USING btree (action);
CREATE INDEX idx_audit_records_actor ON public.audit_records USING btree (actor_type, actor_id);
CREATE INDEX idx_audit_records_occurred_at ON public.audit_records USING btree (occurred_at DESC);
CREATE INDEX idx_audit_records_source_domain ON public.audit_records USING btree (source_domain);
CREATE INDEX idx_audit_records_target ON public.audit_records USING btree (target_type, target_id);
CREATE INDEX idx_auth_refresh_sessions_expires_at ON public.auth_refresh_sessions USING btree (expires_at);
CREATE INDEX idx_auth_refresh_sessions_user_active ON public.auth_refresh_sessions USING btree (user_id) WHERE (status = 'active'::text);
CREATE INDEX idx_auth_refresh_sessions_user_family ON public.auth_refresh_sessions USING btree (user_id, family_id);
CREATE INDEX idx_auth_refresh_sessions_user_status ON public.auth_refresh_sessions USING btree (user_id, status);
CREATE UNIQUE INDEX idx_bank_accounts_user_active_default_unique ON public.bank_accounts USING btree (user_id) WHERE ((is_default = true) AND (deleted_at IS NULL));
CREATE INDEX idx_bank_accounts_user_id ON public.bank_accounts USING btree (user_id, deleted_at) WHERE (deleted_at IS NULL);
CREATE INDEX idx_billing_transactions_payer_id ON public.billing_transactions USING btree (payer_id);
CREATE INDEX idx_billing_transactions_status ON public.billing_transactions USING btree (status);
CREATE INDEX idx_billing_transactions_target_id ON public.billing_transactions USING btree (target_id);
CREATE INDEX idx_block_episodes_pair ON public.block_episodes USING btree (user_a, user_b);
CREATE INDEX idx_block_follow_snapshots_pair ON public.block_follow_snapshots USING btree (user_a, user_b);
CREATE INDEX idx_canonical_geographies_level ON public.canonical_geographies USING btree (level);
CREATE INDEX idx_canonical_geographies_parent ON public.canonical_geographies USING btree (parent_code);
CREATE INDEX idx_cases_status ON public.cases USING btree (status, created_at) WHERE (status = 'open'::public.case_status_enum);
CREATE INDEX idx_cases_subject ON public.cases USING btree (subject_type, subject_id, created_at DESC);
CREATE INDEX idx_chat_media_assets_room_uploader ON public.chat_media_assets USING btree (room_id, uploader_id, status);
CREATE INDEX idx_chat_media_assets_storage_key ON public.chat_media_assets USING btree (storage_key);
CREATE INDEX idx_chat_message_media_assets_msg_sort ON public.chat_message_media_assets USING btree (message_id, sort_order);
CREATE INDEX idx_chat_messages_deleted_at ON public.chat_messages USING btree (deleted_at) WHERE (deleted_at IS NULL);
CREATE INDEX idx_chat_messages_room_id ON public.chat_messages USING btree (room_id, created_at);
CREATE INDEX idx_chat_messages_sender_id ON public.chat_messages USING btree (sender_id);
CREATE INDEX idx_chat_messages_sender_idempotency ON public.chat_messages USING btree (sender_id, idempotency_key);
CREATE INDEX idx_chat_occurrence_auction_src ON public.chat_message_resource_occurrences USING btree (auction_source_id, created_at DESC) WHERE (auction_source_id IS NOT NULL);
CREATE INDEX idx_chat_occurrence_for_sale_src ON public.chat_message_resource_occurrences USING btree (for_sale_source_id, created_at DESC) WHERE (for_sale_source_id IS NOT NULL);
CREATE INDEX idx_chat_occurrence_order_src ON public.chat_message_resource_occurrences USING btree (order_source_id, created_at DESC) WHERE (order_source_id IS NOT NULL);
CREATE INDEX idx_chat_occurrence_post_src ON public.chat_message_resource_occurrences USING btree (post_source_id, created_at DESC) WHERE (post_source_id IS NOT NULL);
CREATE INDEX idx_chat_occurrence_profile_src ON public.chat_message_resource_occurrences USING btree (profile_source_id, created_at DESC) WHERE (profile_source_id IS NOT NULL);
CREATE INDEX idx_chat_rooms_linked_order_id ON public.chat_rooms USING btree (linked_order_id) WHERE (linked_order_id IS NOT NULL);
CREATE INDEX idx_chat_rooms_participant_a ON public.chat_rooms USING btree (participant_a);
CREATE INDEX idx_chat_rooms_participant_b ON public.chat_rooms USING btree (participant_b);
CREATE INDEX idx_comment_commerce_ref_auction ON public.comment_commerce_references USING btree (auction_id) WHERE (auction_id IS NOT NULL);
CREATE INDEX idx_comment_commerce_ref_for_sale ON public.comment_commerce_references USING btree (for_sale_id) WHERE (for_sale_id IS NOT NULL);
CREATE INDEX idx_comment_likes_comment_id ON public.comment_likes USING btree (comment_id);
CREATE INDEX idx_comment_likes_user_id ON public.comment_likes USING btree (user_id);
CREATE INDEX idx_comment_media_comment_id ON public.comment_media USING btree (comment_id, "position");
CREATE INDEX idx_comment_media_storage_key ON public.comment_media USING btree (storage_key);
CREATE INDEX idx_comments_author_id ON public.comments USING btree (author_id);
CREATE INDEX idx_comments_parent_id ON public.comments USING btree (parent_id) WHERE (parent_id IS NOT NULL);
CREATE INDEX idx_comments_target ON public.comments USING btree (target_type, target_id, created_at DESC);
CREATE INDEX idx_commerce_violations_source ON public.commerce_violations USING btree (source_type, source_id);
CREATE INDEX idx_commerce_violations_user ON public.commerce_violations USING btree (user_id, created_at DESC);
CREATE INDEX idx_decisions_case ON public.decisions USING btree (case_id, created_at DESC);
CREATE INDEX idx_discount_usages_discount_id ON public.discount_usages USING btree (discount_id);
CREATE INDEX idx_discount_usages_user_id ON public.discount_usages USING btree (user_id);
CREATE INDEX idx_discounts_is_active ON public.discounts USING btree (is_active, valid_until) WHERE (is_active = true);
CREATE INDEX idx_discounts_seller_id ON public.discounts USING btree (seller_id) WHERE (seller_id IS NOT NULL);
CREATE INDEX idx_enforcements_decision ON public.enforcements USING btree (decision_id);
CREATE INDEX idx_enforcements_status ON public.enforcements USING btree (status, next_attempt_at) WHERE (status = ANY (ARRAY['pending'::public.enforcement_status_enum, 'processing'::public.enforcement_status_enum]));
CREATE INDEX idx_enforcements_target ON public.enforcements USING btree (target_type, target_id);
CREATE INDEX idx_escrows_order_id ON public.escrows USING btree (order_id);
CREATE INDEX idx_escrows_payment_id ON public.escrows USING btree (payment_id);
CREATE INDEX idx_escrows_status ON public.escrows USING btree (status) WHERE (status = 'holding'::public.escrow_status_enum);
CREATE INDEX idx_external_product_media_deleted_at ON public.external_product_media USING btree (deleted_at) WHERE (deleted_at IS NULL);
CREATE INDEX idx_external_product_media_external_product_id ON public.external_product_media USING btree (external_product_id);
CREATE INDEX idx_external_product_media_storage_key ON public.external_product_media USING btree (storage_key);
CREATE INDEX idx_external_product_review_history_product_created_at ON public.external_product_review_history USING btree (external_product_id, created_at DESC);
CREATE INDEX idx_external_products_deleted_at ON public.external_products USING btree (deleted_at) WHERE (deleted_at IS NULL);
CREATE INDEX idx_external_products_normalized_external_url ON public.external_products USING btree (normalized_external_url);
CREATE INDEX idx_external_products_owner_user_id ON public.external_products USING btree (owner_user_id);
CREATE INDEX idx_external_products_review_status ON public.external_products USING btree (review_status);
CREATE UNIQUE INDEX idx_fcm_tokens_token ON public.fcm_tokens USING btree (token);
CREATE INDEX idx_fcm_tokens_user_active ON public.fcm_tokens USING btree (user_id, last_used_at DESC) WHERE (is_active = true);
CREATE UNIQUE INDEX idx_fcm_tokens_user_device ON public.fcm_tokens USING btree (user_id, device_id);
CREATE INDEX idx_fcm_tokens_user_id ON public.fcm_tokens USING btree (user_id);
CREATE INDEX idx_financial_accounts_account_type ON public.financial_accounts USING btree (account_type);
CREATE INDEX idx_financial_accounts_user_id ON public.financial_accounts USING btree (user_id);
CREATE INDEX idx_for_sales_product_id ON public.for_sales USING btree (product_id);
CREATE INDEX idx_for_sales_seller_id ON public.for_sales USING btree (seller_id);
CREATE INDEX idx_for_sales_status ON public.for_sales USING btree (status);
CREATE INDEX idx_idempotency_records_created_at ON public.idempotency_records USING btree (created_at);
CREATE INDEX idx_idempotency_records_expires_at ON public.idempotency_records USING btree (expires_at) WHERE (expires_at IS NOT NULL);
CREATE INDEX idx_idempotency_records_operation ON public.idempotency_records USING btree (operation);
CREATE INDEX idx_idempotency_records_user_id ON public.idempotency_records USING btree (user_id);
CREATE INDEX idx_ledger_entries_account_time ON public.ledger_entries USING btree (account_id, created_at);
CREATE UNIQUE INDEX idx_ledger_entries_entry_sequence ON public.ledger_entries USING btree (entry_sequence) WHERE (entry_sequence IS NOT NULL);
CREATE INDEX idx_ledger_entries_transaction_id ON public.ledger_entries USING btree (transaction_id);
CREATE INDEX idx_ledger_transactions_order_id ON public.ledger_transactions USING btree (order_id) WHERE (order_id IS NOT NULL);
CREATE INDEX idx_ledger_transactions_payment_id ON public.ledger_transactions USING btree (payment_id) WHERE (payment_id IS NOT NULL);
CREATE INDEX idx_ledger_transactions_reference ON public.ledger_transactions USING btree (reference_type, reference_id);
CREATE INDEX idx_media_staging_expires_at ON public.media_staging USING btree (expires_at);
CREATE INDEX idx_media_staging_intent_id ON public.media_staging USING btree (intent_id);
CREATE INDEX idx_mention_occurrences_comment_user ON public.mention_occurrences USING btree (comment_id, user_id) WHERE (comment_id IS NOT NULL);
CREATE INDEX idx_mention_occurrences_post_user ON public.mention_occurrences USING btree (post_id, user_id) WHERE (post_id IS NOT NULL);
CREATE INDEX idx_mention_occurrences_user ON public.mention_occurrences USING btree (user_id);
CREATE INDEX idx_ndl_created_at ON public.notification_delivery_log USING btree (created_at);
CREATE INDEX idx_ndl_notification_id ON public.notification_delivery_log USING btree (notification_id, created_at DESC);
CREATE INDEX idx_ndl_user_status ON public.notification_delivery_log USING btree (user_id, status, created_at DESC);
CREATE INDEX idx_negotiation_price_history_changed_by_user_id ON public.negotiation_price_history USING btree (changed_by_user_id);
CREATE INDEX idx_negotiation_price_history_session_id ON public.negotiation_price_history USING btree (session_id);
CREATE INDEX idx_negotiation_sessions_buyer_id ON public.negotiation_sessions USING btree (buyer_id);
CREATE INDEX idx_negotiation_sessions_chat_room_id ON public.negotiation_sessions USING btree (chat_room_id) WHERE (chat_room_id IS NOT NULL);
CREATE INDEX idx_negotiation_sessions_expires_at ON public.negotiation_sessions USING btree (expires_at) WHERE (status = 'active'::public.negotiation_status_enum);
CREATE INDEX idx_negotiation_sessions_for_sale_id ON public.negotiation_sessions USING btree (for_sale_id) WHERE (for_sale_id IS NOT NULL);
CREATE INDEX idx_negotiation_sessions_order_id ON public.negotiation_sessions USING btree (order_id) WHERE (order_id IS NOT NULL);
CREATE INDEX idx_negotiation_sessions_seller_id ON public.negotiation_sessions USING btree (seller_id);
CREATE INDEX idx_negotiation_sessions_status ON public.negotiation_sessions USING btree (status);
CREATE INDEX idx_notifications_admin_work_inbox ON public.notifications USING btree (recipient_id, created_at DESC, id DESC) WHERE (audience = 'admin_work'::public.notification_audience_enum);
CREATE INDEX idx_notifications_admin_work_unread ON public.notifications USING btree (recipient_id, created_at DESC) WHERE ((audience = 'admin_work'::public.notification_audience_enum) AND (is_read = false));
CREATE INDEX idx_notifications_is_read ON public.notifications USING btree (recipient_id, is_read) WHERE (is_read = false);
CREATE INDEX idx_notifications_recipient_id ON public.notifications USING btree (recipient_id, created_at DESC);
CREATE INDEX idx_order_items_order_id ON public.order_items USING btree (order_id);
CREATE INDEX idx_order_items_product_id ON public.order_items USING btree (product_id);
CREATE INDEX idx_order_overdue_reminders_order_tier ON public.order_overdue_reminders USING btree (order_id, tier);
CREATE INDEX idx_order_ratings_buyer_id ON public.order_ratings USING btree (buyer_id);
CREATE INDEX idx_order_ratings_seller_id ON public.order_ratings USING btree (seller_id);
CREATE INDEX idx_order_ratings_valid ON public.order_ratings USING btree (order_id) WHERE (invalidated_at IS NULL);
CREATE INDEX idx_order_shipping_proofs_order_id ON public.order_shipping_proofs USING btree (order_id);
CREATE INDEX idx_order_summaries_buyer_id ON public.order_summaries USING btree (buyer_id);
CREATE INDEX idx_order_summaries_created_at ON public.order_summaries USING btree (created_at DESC);
CREATE INDEX idx_order_summaries_seller_id ON public.order_summaries USING btree (seller_id);
CREATE INDEX idx_order_summaries_status ON public.order_summaries USING btree (status);
CREATE INDEX idx_orders_buyer_id ON public.orders USING btree (buyer_id);
CREATE UNIQUE INDEX idx_orders_buyer_idempotency ON public.orders USING btree (buyer_id, idempotency_key) WHERE (idempotency_key IS NOT NULL);
CREATE INDEX idx_orders_created_at ON public.orders USING btree (created_at DESC);
CREATE UNIQUE INDEX idx_orders_order_number ON public.orders USING btree (order_number) WHERE (order_number IS NOT NULL);
CREATE INDEX idx_orders_payment_expires_at ON public.orders USING btree (payment_expires_at) WHERE (status = 'pending_payment'::public.order_status_enum);
CREATE UNIQUE INDEX idx_orders_pricing_token_id ON public.orders USING btree (pricing_token_id) WHERE (pricing_token_id IS NOT NULL);
CREATE INDEX idx_orders_ready_to_ship_by ON public.orders USING btree (ready_to_ship_by) WHERE (status = 'paid'::public.order_status_enum);
CREATE INDEX idx_orders_seller_completed_at ON public.orders USING btree (seller_id, completed_at) WHERE (status = 'completed'::public.order_status_enum);
CREATE INDEX idx_orders_seller_id ON public.orders USING btree (seller_id);
CREATE INDEX idx_orders_seller_timeout_at ON public.orders USING btree (seller_id, updated_at) WHERE (status = 'cancelled_timeout'::public.order_status_enum);
CREATE INDEX idx_orders_source ON public.orders USING btree (source_type, source_id);
CREATE INDEX idx_orders_status ON public.orders USING btree (status);
CREATE INDEX idx_outbox_claimable ON public.outbox USING btree (status, next_attempt_at, created_at) WHERE (status = ANY (ARRAY['pending'::public.outbox_status_enum, 'failed'::public.outbox_status_enum]));
CREATE INDEX idx_outbox_consumer_inbox_event_id ON public.outbox_consumer_inbox USING btree (event_id);
CREATE INDEX idx_outbox_consumer_inbox_processed_at ON public.outbox_consumer_inbox USING btree (processed_at DESC);
CREATE INDEX idx_outbox_dead_letter_at ON public.outbox USING btree (dead_letter_at DESC) WHERE (status = 'dead_letter'::public.outbox_status_enum);
CREATE INDEX idx_outbox_processing_stale ON public.outbox USING btree (updated_at) WHERE (status = 'processing'::public.outbox_status_enum);
CREATE INDEX idx_payment_attempts_order_id ON public.payment_attempts USING btree (order_id);
CREATE INDEX idx_payment_attempts_user_id ON public.payment_attempts USING btree (user_id);
CREATE INDEX idx_payment_webhook_events_captured_after_expiry ON public.payment_webhook_events USING btree (status, received_at DESC) WHERE (status = 'captured_after_expiry'::public.payment_webhook_status_enum);
CREATE INDEX idx_payment_webhook_events_event_id ON public.payment_webhook_events USING btree (event_id);
CREATE INDEX idx_payment_webhook_events_payment_id ON public.payment_webhook_events USING btree (payment_id);
CREATE INDEX idx_payment_webhook_events_review_status ON public.payment_webhook_events USING btree (status, received_at DESC) WHERE (status = ANY (ARRAY['manual_review'::public.payment_webhook_status_enum, 'quarantined'::public.payment_webhook_status_enum, 'terminal_review'::public.payment_webhook_status_enum]));
CREATE INDEX idx_payment_webhook_events_status ON public.payment_webhook_events USING btree (status) WHERE (status = 'pending'::public.payment_webhook_status_enum);
CREATE INDEX idx_payments_expires_at ON public.payments USING btree (expired_at) WHERE (status = 'pending'::public.payment_status_enum);
CREATE INDEX idx_payments_reference ON public.payments USING btree (reference_type, reference_id);
CREATE INDEX idx_payments_status ON public.payments USING btree (status);
CREATE INDEX idx_payments_user_id ON public.payments USING btree (user_id);
CREATE INDEX idx_post_hashtags_hashtag ON public.post_hashtags USING btree (hashtag);
CREATE INDEX idx_post_hashtags_hashtag_trgm ON public.post_hashtags USING gin (hashtag public.gin_trgm_ops);
CREATE INDEX idx_post_hashtags_post_id ON public.post_hashtags USING btree (post_id);
CREATE INDEX idx_post_likes_post_id ON public.post_likes USING btree (post_id);
CREATE INDEX idx_post_likes_user_id ON public.post_likes USING btree (user_id);
CREATE INDEX idx_post_media_post_id ON public.post_media USING btree (post_id, "position");
CREATE INDEX idx_post_resource_occurrences_auction_source ON public.post_resource_occurrences USING btree (auction_source_id, created_at DESC) WHERE (auction_source_id IS NOT NULL);
CREATE INDEX idx_post_resource_occurrences_for_sale_source ON public.post_resource_occurrences USING btree (for_sale_source_id, created_at DESC) WHERE (for_sale_source_id IS NOT NULL);
CREATE INDEX idx_post_resource_occurrences_post_source ON public.post_resource_occurrences USING btree (post_source_id, created_at DESC) WHERE (post_source_id IS NOT NULL);
CREATE INDEX idx_post_resource_occurrences_profile_source ON public.post_resource_occurrences USING btree (profile_source_id, created_at DESC) WHERE (profile_source_id IS NOT NULL);
CREATE INDEX idx_post_tagged_users_user ON public.post_tagged_users USING btree (user_id);
CREATE INDEX idx_posts_author_id ON public.posts USING btree (author_id, created_at DESC);
CREATE INDEX idx_posts_author_trash ON public.posts USING btree (author_id, deleted_at DESC) WHERE ((deleted_at IS NOT NULL) AND (deletion_source = 'user'::text));
CREATE INDEX idx_posts_caption_trgm ON public.posts USING gin (caption public.gin_trgm_ops);
CREATE INDEX idx_posts_search_vector ON public.posts USING gin (search_vector);
CREATE INDEX idx_posts_status ON public.posts USING btree (status);
CREATE INDEX idx_posts_trash_purge ON public.posts USING btree (deleted_at) WHERE ((deleted_at IS NOT NULL) AND (deletion_source = 'user'::text));
CREATE INDEX idx_posts_visibility ON public.posts USING btree (visibility);
CREATE INDEX idx_pricing_tokens_expires_at ON public.pricing_tokens USING btree (expires_at);
CREATE INDEX idx_pricing_tokens_is_used ON public.pricing_tokens USING btree (is_used);
CREATE UNIQUE INDEX idx_pricing_tokens_order_id_unique ON public.pricing_tokens USING btree (order_id) WHERE ((order_id IS NOT NULL) AND (order_id <> '00000000-0000-0000-0000-000000000000'::uuid));
CREATE INDEX idx_pricing_tokens_product_id ON public.pricing_tokens USING btree (product_id) WHERE (product_id IS NOT NULL);
CREATE INDEX idx_pricing_tokens_shipping_quote_id ON public.pricing_tokens USING btree (shipping_quote_id) WHERE (shipping_quote_id IS NOT NULL);
CREATE INDEX idx_pricing_tokens_source ON public.pricing_tokens USING btree (source_type, source_id) WHERE (source_id IS NOT NULL);
CREATE INDEX idx_pricing_tokens_user_id ON public.pricing_tokens USING btree (user_id);
CREATE INDEX idx_product_shipping_options_shipping_option_id ON public.product_shipping_options USING btree (shipping_option_id);
CREATE INDEX idx_products_created_at ON public.products USING btree (created_at DESC);
CREATE INDEX idx_products_seller_id ON public.products USING btree (seller_id);
CREATE INDEX idx_products_variety_id ON public.products USING btree (variety_id);
CREATE INDEX idx_promotion_contract_creative_media_creative_sort ON public.promotion_contract_creative_media USING btree (creative_id, sort_order, created_at);
CREATE INDEX idx_promotion_contract_creatives_status ON public.promotion_contract_creatives USING btree (status);
CREATE INDEX idx_promotion_contract_geographies_city ON public.promotion_contract_geographies USING btree (city_id);
CREATE INDEX idx_promotion_contract_geographies_contract ON public.promotion_contract_geographies USING btree (contract_id);
CREATE INDEX idx_promotion_contract_review_history_contract ON public.promotion_contract_review_history USING btree (contract_id, created_at);
CREATE INDEX idx_promotion_contract_targets_contract_position ON public.promotion_contract_targets USING btree (contract_id, "position");
CREATE INDEX idx_promotion_contract_targets_target ON public.promotion_contract_targets USING btree (target_type, target_id);
CREATE INDEX idx_promotion_contracts_paused ON public.promotion_contracts USING btree (paused_at) WHERE (status = 'paused'::public.promotion_contract_status_enum);
CREATE INDEX idx_promotion_contracts_pending_review ON public.promotion_contracts USING btree (submitted_at) WHERE (status = 'pending_review'::public.promotion_contract_status_enum);
CREATE INDEX idx_promotion_contracts_prepared_funding_due ON public.promotion_contracts USING btree (funding_expires_at) WHERE (status = 'prepared'::public.promotion_contract_status_enum);
CREATE INDEX idx_promotion_contracts_seller_id ON public.promotion_contracts USING btree (seller_id);
CREATE INDEX idx_promotion_contracts_status ON public.promotion_contracts USING btree (status);
CREATE INDEX idx_promotion_creative_media_assets_url ON public.promotion_creative_media_assets USING btree (url);
CREATE INDEX idx_promotion_delivery_tickets_contract_id ON public.promotion_delivery_tickets USING btree (contract_id);
CREATE INDEX idx_promotion_delivery_tickets_status ON public.promotion_delivery_tickets USING btree (status);
CREATE INDEX idx_promotion_qualified_impressions_contract_id ON public.promotion_qualified_impressions USING btree (contract_id);
CREATE INDEX idx_push_retry_queue_next_attempt ON public.push_retry_queue USING btree (next_attempt_at, expires_at);
CREATE UNIQUE INDEX idx_push_retry_queue_notif_token ON public.push_retry_queue USING btree (notification_id, fcm_token);
CREATE INDEX idx_push_retry_queue_recipient ON public.push_retry_queue USING btree (recipient_id, created_at DESC);
CREATE INDEX idx_push_retry_queue_status_next ON public.push_retry_queue USING btree (status, next_attempt_at);
CREATE INDEX idx_push_retry_queue_status_updated ON public.push_retry_queue USING btree (status, updated_at DESC);
CREATE INDEX idx_push_retry_queue_token_deactivation ON public.push_retry_queue USING btree (fcm_token) WHERE (token_deactivation_pending = true);
CREATE INDEX idx_push_retry_queue_token_deactivation_next ON public.push_retry_queue USING btree (token_deactivation_next_at) WHERE (token_deactivation_pending = true);
CREATE INDEX idx_reconciliation_results_checked_at ON public.reconciliation_results USING btree (checked_at DESC);
CREATE INDEX idx_reconciliation_results_severity ON public.reconciliation_results USING btree (severity);
CREATE INDEX idx_refund_evidence_refund_id_created_at ON public.refund_evidence USING btree (refund_id, created_at);
CREATE INDEX idx_refunds_buyer_id ON public.refunds USING btree (buyer_id);
CREATE UNIQUE INDEX idx_refunds_gateway_idempotency_key ON public.refunds USING btree (gateway_idempotency_key) WHERE (gateway_idempotency_key IS NOT NULL);
CREATE INDEX idx_refunds_gateway_refund_id ON public.refunds USING btree (gateway_refund_id) WHERE (gateway_refund_id IS NOT NULL);
CREATE INDEX idx_refunds_gateway_status ON public.refunds USING btree (gateway_status);
CREATE INDEX idx_refunds_order_id ON public.refunds USING btree (order_id);
CREATE UNIQUE INDEX idx_refunds_request_idempotency_key ON public.refunds USING btree (request_idempotency_key) WHERE (request_idempotency_key IS NOT NULL);
CREATE INDEX idx_refunds_seller_id ON public.refunds USING btree (seller_id);
CREATE INDEX idx_refunds_status ON public.refunds USING btree (status);
CREATE INDEX idx_reports_case_id ON public.reports USING btree (case_id) WHERE (case_id IS NOT NULL);
CREATE INDEX idx_reports_reporter ON public.reports USING btree (reporter_id, created_at DESC);
CREATE INDEX idx_reports_subject ON public.reports USING btree (subject_type, subject_id, created_at DESC);
CREATE INDEX idx_resolution_case_events_case ON public.resolution_case_events USING btree (case_id, created_at);
CREATE INDEX idx_resolution_cases_seller_deadline ON public.resolution_cases USING btree (seller_response_deadline) WHERE ((status = 'awaiting_seller'::text) AND (closed_at IS NULL));
CREATE INDEX idx_resolution_cases_status ON public.resolution_cases USING btree (status);
CREATE INDEX idx_saved_items_target_type ON public.saved_items USING btree (user_id, target_type);
CREATE INDEX idx_saved_items_user_id ON public.saved_items USING btree (user_id, created_at DESC);
CREATE INDEX idx_search_history_user_id ON public.search_history USING btree (user_id, created_at DESC);
CREATE INDEX idx_seller_monthly_metrics_seller_id ON public.seller_monthly_metrics USING btree (seller_id, year DESC, month DESC);
CREATE INDEX idx_seller_profiles_tier ON public.seller_profiles USING btree (tier);
CREATE INDEX idx_seller_profiles_user_id ON public.seller_profiles USING btree (user_id);
CREATE INDEX idx_seller_subscriptions_expires_at ON public.seller_subscriptions USING btree (expires_at) WHERE (status = 'active'::public.subscription_status_enum);
CREATE INDEX idx_seller_subscriptions_status ON public.seller_subscriptions USING btree (status);
CREATE INDEX idx_seller_subscriptions_user_created_at_desc ON public.seller_subscriptions USING btree (user_id, created_at DESC);
CREATE INDEX idx_seller_subscriptions_user_id ON public.seller_subscriptions USING btree (user_id);
CREATE INDEX idx_shipping_coverages_shipping_option_id ON public.shipping_coverages USING btree (shipping_option_id);
CREATE INDEX idx_shipping_options_is_active ON public.shipping_options USING btree (seller_id, is_active) WHERE (is_active = true);
CREATE INDEX idx_shipping_options_seller_id ON public.shipping_options USING btree (seller_id);
CREATE INDEX idx_shipping_quotes_buyer_id ON public.shipping_quotes USING btree (buyer_id);
CREATE INDEX idx_shipping_quotes_chat_id ON public.shipping_quotes USING btree (chat_id);
CREATE INDEX idx_shipping_quotes_context_lookup ON public.shipping_quotes USING btree (chat_id, product_id, source_type, source_id, seller_id, buyer_id, created_at DESC);
CREATE INDEX idx_shipping_quotes_current_active_lookup ON public.shipping_quotes USING btree (chat_id, product_id, source_type, source_id, seller_id, buyer_id, created_at DESC) WHERE ((status = 'ACTIVE'::public.shipping_quote_status_enum) AND (superseded_at IS NULL));
CREATE INDEX idx_shipping_quotes_product_id ON public.shipping_quotes USING btree (product_id) WHERE (product_id IS NOT NULL);
CREATE INDEX idx_shipping_quotes_seller_id ON public.shipping_quotes USING btree (seller_id);
CREATE INDEX idx_shipping_quotes_source ON public.shipping_quotes USING btree (source_type, source_id) WHERE (source_id IS NOT NULL);
CREATE INDEX idx_shipping_quotes_status ON public.shipping_quotes USING btree (status) WHERE (status = 'ACTIVE'::public.shipping_quote_status_enum);
CREATE INDEX idx_shipping_quotes_superseded_by_id ON public.shipping_quotes USING btree (superseded_by_id) WHERE (superseded_by_id IS NOT NULL);
CREATE INDEX idx_support_ticket_events_ticket_id ON public.support_ticket_events USING btree (ticket_id, created_at DESC);
CREATE INDEX idx_support_tickets_assigned_admin_id ON public.support_tickets USING btree (assigned_admin_id) WHERE (assigned_admin_id IS NOT NULL);
CREATE INDEX idx_support_tickets_sla_first_response ON public.support_tickets USING btree (created_at) WHERE (status = ANY (ARRAY['open'::public.ticket_status_enum, 'in_progress'::public.ticket_status_enum, 'waiting_user'::public.ticket_status_enum]));
CREATE INDEX idx_support_tickets_sla_resolution ON public.support_tickets USING btree (created_at) WHERE (status = ANY (ARRAY['open'::public.ticket_status_enum, 'in_progress'::public.ticket_status_enum, 'waiting_user'::public.ticket_status_enum]));
CREATE INDEX idx_support_tickets_status ON public.support_tickets USING btree (status);
CREATE INDEX idx_support_tickets_user_id ON public.support_tickets USING btree (user_id, created_at DESC);
CREATE UNIQUE INDEX idx_system_alerts_active_group_key ON public.system_alerts USING btree (group_key) WHERE ((group_key IS NOT NULL) AND (status = ANY (ARRAY['active'::text, 'open'::text])));
CREATE INDEX idx_system_alerts_dedup_key ON public.system_alerts USING btree (dedup_key, created_at DESC) WHERE (dedup_key <> ''::text);
CREATE INDEX idx_system_alerts_dedup_key_created ON public.system_alerts USING btree (dedup_key, created_at DESC) WHERE (dedup_key <> ''::text);
CREATE INDEX idx_system_alerts_dedup_key_status ON public.system_alerts USING btree (dedup_key, status, created_at DESC) WHERE (dedup_key <> ''::text);
CREATE INDEX idx_system_alerts_entity_type_id ON public.system_alerts USING btree (entity_type, entity_id);
CREATE INDEX idx_system_alerts_group_key ON public.system_alerts USING btree (group_key) WHERE (group_key IS NOT NULL);
CREATE INDEX idx_system_alerts_severity_status ON public.system_alerts USING btree (severity, status, created_at DESC);
CREATE INDEX idx_system_alerts_status_created ON public.system_alerts USING btree (status, created_at DESC);
CREATE INDEX idx_terms_acceptances_user_id ON public.terms_acceptances USING btree (user_id);
CREATE INDEX idx_user_blocks_blocked_id ON public.user_blocks USING btree (blocked_id);
CREATE INDEX idx_user_blocks_blocker_id ON public.user_blocks USING btree (blocker_id);
CREATE INDEX idx_user_capabilities_active ON public.user_capabilities USING btree (user_id, capability) WHERE (revoked_at IS NULL);
CREATE INDEX idx_user_capabilities_by_capability ON public.user_capabilities USING btree (capability, user_id) WHERE (revoked_at IS NULL);
CREATE INDEX idx_user_capabilities_expires_at ON public.user_capabilities USING btree (expires_at) WHERE (expires_at IS NOT NULL);
CREATE INDEX idx_user_capabilities_user_id ON public.user_capabilities USING btree (user_id, capability);
CREATE INDEX idx_user_follows_follower_id ON public.user_follows USING btree (follower_id);
CREATE INDEX idx_user_follows_following_id ON public.user_follows USING btree (following_id);
CREATE INDEX idx_user_mutes_muted_id ON public.user_mutes USING btree (muted_id);
CREATE INDEX idx_user_mutes_muter_id ON public.user_mutes USING btree (muter_id);
CREATE INDEX idx_user_profiles_location ON public.user_profiles USING btree (city, province);
CREATE INDEX idx_user_profiles_username ON public.user_profiles USING btree (username);
CREATE INDEX idx_user_verifications_review_queue ON public.user_verifications USING btree (status) WHERE (status = 'pending_review'::public.seller_verification_status_enum);
CREATE INDEX idx_user_verifications_status ON public.user_verifications USING btree (status);
CREATE INDEX idx_user_warnings_user_id_active ON public.user_warnings USING btree (user_id) WHERE (is_active = true);
CREATE INDEX idx_user_warnings_user_id_created ON public.user_warnings USING btree (user_id, created_at DESC);
CREATE INDEX idx_users_account_status ON public.users USING btree (account_status);
CREATE INDEX idx_users_deleted_at ON public.users USING btree (deleted_at) WHERE (deleted_at IS NOT NULL);
CREATE INDEX idx_users_email ON public.users USING btree (email);
CREATE INDEX idx_users_firebase_uid ON public.users USING btree (firebase_uid);
CREATE INDEX idx_varieties_active_sort ON public.varieties USING btree (is_active, sort_order, display_name);
CREATE INDEX idx_verification_documents_user_id ON public.verification_documents USING btree (user_id);
CREATE INDEX idx_verified_nik_bindings_user_id ON public.verified_nik_bindings USING btree (user_id);
CREATE INDEX idx_withdrawals_bank_account_id ON public.withdrawals USING btree (bank_account_id);
CREATE INDEX idx_withdrawals_gateway_reference_no ON public.withdrawals USING btree (gateway_reference_no) WHERE (gateway_reference_no <> ''::text);
CREATE UNIQUE INDEX idx_withdrawals_idempotency_key ON public.withdrawals USING btree (idempotency_key) WHERE (idempotency_key <> ''::text);
CREATE UNIQUE INDEX payment_webhook_events_notification_key_key ON public.payment_webhook_events USING btree (notification_key);
CREATE INDEX product_view_events_product_id_time_idx ON public.product_view_events USING btree (product_id, viewed_at DESC);
CREATE UNIQUE INDEX promotion_qualified_impressions_evidence_unique ON public.promotion_qualified_impressions USING btree (evidence_id) WHERE (evidence_id IS NOT NULL);
CREATE UNIQUE INDEX saved_items_user_target_unique ON public.saved_items USING btree (user_id, target_type, target_id);
CREATE UNIQUE INDEX seller_monthly_metrics_seller_id_year_month_key ON public.seller_monthly_metrics USING btree (seller_id, year, month);
CREATE INDEX support_greeting_templates_locale_idx ON public.support_greeting_templates USING btree (locale, tone, sort_order) WHERE is_active;
CREATE INDEX support_quick_replies_locale_idx ON public.support_quick_replies USING btree (locale, category, sort_order) WHERE is_active;
CREATE UNIQUE INDEX uniq_active_auction_per_product ON public.auctions USING btree (product_id) WHERE (status = ANY (ARRAY['scheduled'::public.auction_status_enum, 'active'::public.auction_status_enum, 'waiting_settlement'::public.auction_status_enum]));
CREATE UNIQUE INDEX uniq_active_case_per_subject ON public.cases USING btree (subject_type, subject_id) WHERE (status = 'open'::public.case_status_enum);
CREATE UNIQUE INDEX uniq_active_for_sale_per_product ON public.for_sales USING btree (product_id) WHERE (status = ANY (ARRAY['active'::public.for_sale_status_enum]));
CREATE UNIQUE INDEX uniq_financial_accounts_promotion_allocation_holder ON public.financial_accounts USING btree (user_id, account_type, holder_id) WHERE ((user_id IS NOT NULL) AND ((account_type)::text = 'PROMOTION_ALLOCATION'::text) AND (holder_id IS NOT NULL));
CREATE UNIQUE INDEX uniq_financial_accounts_system_account_type ON public.financial_accounts USING btree (account_type) WHERE (user_id IS NULL);
CREATE UNIQUE INDEX uniq_financial_accounts_user_account_type ON public.financial_accounts USING btree (user_id, account_type) WHERE ((user_id IS NOT NULL) AND ((account_type)::text <> 'PROMOTION_ALLOCATION'::text));
CREATE UNIQUE INDEX uniq_notification_event ON public.notifications USING btree (recipient_id, actor_key, type, entity_id);
CREATE UNIQUE INDEX uniq_reports_one_per_reporter_subject ON public.reports USING btree (reporter_id, subject_type, subject_id);
CREATE UNIQUE INDEX uniq_shipping_city_overrides ON public.shipping_city_overrides USING btree (shipping_coverage_id, city_code);
CREATE UNIQUE INDEX uniq_shipping_coverages ON public.shipping_coverages USING btree (shipping_option_id, province_code);
CREATE UNIQUE INDEX uq_mention_occurrences_comment_start ON public.mention_occurrences USING btree (comment_id, start_offset) WHERE (comment_id IS NOT NULL);
CREATE UNIQUE INDEX uq_mention_occurrences_post_start ON public.mention_occurrences USING btree (post_id, start_offset) WHERE (post_id IS NOT NULL);
CREATE UNIQUE INDEX uq_shipping_options_seller_name_internal_purpose_ci ON public.shipping_options USING btree (seller_id, lower(name), lower(COALESCE(internal_purpose, ''::text)));
CREATE UNIQUE INDEX uq_shipping_quotes_current_active_context ON public.shipping_quotes USING btree (chat_id, product_id, source_type, source_id, seller_id, buyer_id) WHERE ((status = 'ACTIVE'::public.shipping_quote_status_enum) AND (superseded_at IS NULL));
CREATE UNIQUE INDEX user_capabilities_unique_active_capability ON public.user_capabilities USING btree (user_id, capability) WHERE ((revoked_at IS NULL) AND (resource_id IS NULL));
CREATE UNIQUE INDEX users_email_normalized_key ON public.users USING btree (lower(btrim(email))) WHERE ((email IS NOT NULL) AND (btrim(email) <> ''::text));
CREATE UNIQUE INDEX ux_audit_records_idempotency_key ON public.audit_records USING btree (idempotency_key) WHERE (idempotency_key IS NOT NULL);
CREATE UNIQUE INDEX ux_billing_transactions_promotion_contract_funding ON public.billing_transactions USING btree (target_id) WHERE (type = 'promotion_contract_funding'::public.billing_type_enum);
CREATE UNIQUE INDEX ux_negotiation_one_active_per_buyer_for_sale ON public.negotiation_sessions USING btree (resource_type, for_sale_id, buyer_id) WHERE ((status = ANY (ARRAY['active'::public.negotiation_status_enum, 'accepted'::public.negotiation_status_enum])) AND (order_id IS NULL));
CREATE UNIQUE INDEX ux_promotion_contract_creative_media_asset ON public.promotion_contract_creative_media USING btree (creative_id, asset_id);
CREATE UNIQUE INDEX ux_promotion_contract_creative_media_sort ON public.promotion_contract_creative_media USING btree (creative_id, sort_order);
CREATE UNIQUE INDEX ux_promotion_contract_review_history_one_decision ON public.promotion_contract_review_history USING btree (contract_id) WHERE (action = ANY (ARRAY['approve'::text, 'reject'::text]));
CREATE UNIQUE INDEX ux_promotion_contract_review_history_one_submit ON public.promotion_contract_review_history USING btree (contract_id) WHERE (action = 'submit'::text);
CREATE UNIQUE INDEX ux_promotion_contract_targets_single_external_creative ON public.promotion_contract_targets USING btree (contract_id) WHERE (target_type = 'external_creative'::public.promotion_target_type_enum);
CREATE UNIQUE INDEX ux_promotion_contracts_one_nonfinalized_external_per_seller ON public.promotion_contracts USING btree (seller_id) WHERE ((kind = 'external'::public.promotion_contract_kind_enum) AND (status = ANY (ARRAY['pending_review'::public.promotion_contract_status_enum, 'prepared'::public.promotion_contract_status_enum, 'active'::public.promotion_contract_status_enum, 'paused'::public.promotion_contract_status_enum, 'finalizing'::public.promotion_contract_status_enum])));
CREATE UNIQUE INDEX ux_promotion_contracts_one_nonfinalized_internal_per_seller ON public.promotion_contracts USING btree (seller_id) WHERE ((kind = 'internal'::public.promotion_contract_kind_enum) AND (status = ANY (ARRAY['pending_review'::public.promotion_contract_status_enum, 'prepared'::public.promotion_contract_status_enum, 'active'::public.promotion_contract_status_enum, 'paused'::public.promotion_contract_status_enum, 'finalizing'::public.promotion_contract_status_enum])));
CREATE UNIQUE INDEX ux_resolution_cases_active_order ON public.resolution_cases USING btree (order_id) WHERE (closed_at IS NULL);
CREATE TRIGGER addresses_sync_auctions_location AFTER INSERT OR DELETE OR UPDATE ON public.addresses FOR EACH ROW EXECUTE FUNCTION public.sync_auctions_location();
CREATE TRIGGER addresses_sync_for_sales_location AFTER INSERT OR DELETE OR UPDATE ON public.addresses FOR EACH ROW EXECUTE FUNCTION public.sync_for_sales_location();
CREATE TRIGGER auctions_search_rev_bump BEFORE UPDATE ON public.auctions FOR EACH ROW EXECUTE FUNCTION public.auctions_bump_search_rev();
CREATE TRIGGER for_sales_search_rev_bump BEFORE UPDATE ON public.for_sales FOR EACH ROW EXECUTE FUNCTION public.for_sales_bump_search_rev();
CREATE TRIGGER products_auctions_search_rev_bump AFTER INSERT OR DELETE OR UPDATE ON public.products FOR EACH ROW EXECUTE FUNCTION public.products_bump_auctions_search_rev();
CREATE TRIGGER products_search_rev_bump AFTER INSERT OR DELETE OR UPDATE ON public.products FOR EACH ROW EXECUTE FUNCTION public.products_bump_for_sales_search_rev();
CREATE TRIGGER trg_auctions_permanent_exclusivity BEFORE INSERT OR UPDATE ON public.auctions FOR EACH ROW EXECUTE FUNCTION public.enforce_permanent_selling_surface_exclusivity();
CREATE TRIGGER trg_audit_records_immutable BEFORE DELETE OR UPDATE ON public.audit_records FOR EACH ROW EXECUTE FUNCTION public.prevent_audit_records_mutation();
CREATE TRIGGER trg_commerce_violations_immutable BEFORE DELETE OR UPDATE ON public.commerce_violations FOR EACH ROW EXECUTE FUNCTION public.prevent_commerce_violations_mutation();
CREATE TRIGGER trg_decisions_immutable BEFORE UPDATE ON public.decisions FOR EACH ROW EXECUTE FUNCTION public.prevent_decisions_update();
CREATE TRIGGER trg_for_sales_permanent_exclusivity BEFORE INSERT OR UPDATE ON public.for_sales FOR EACH ROW EXECUTE FUNCTION public.enforce_permanent_selling_surface_exclusivity();
CREATE TRIGGER trg_for_sales_single_row_per_product BEFORE INSERT OR UPDATE OF product_id ON public.for_sales FOR EACH ROW EXECUTE FUNCTION public.enforce_single_for_sale_row_per_product();
CREATE TRIGGER trg_notifications_demote_deleted_actor BEFORE DELETE ON public.users FOR EACH ROW EXECUTE FUNCTION public.notifications_demote_deleted_actor();
CREATE TRIGGER trg_outbox_envelope_immutable BEFORE UPDATE ON public.outbox FOR EACH ROW EXECUTE FUNCTION public.prevent_outbox_immutable_fields_mutation();
CREATE TRIGGER trg_post_resource_occurrences_immutable BEFORE UPDATE ON public.post_resource_occurrences FOR EACH ROW EXECUTE FUNCTION public.prevent_post_resource_occurrences_update();
CREATE TRIGGER trg_products_selling_surface_immutability BEFORE UPDATE OF selling_surface ON public.products FOR EACH ROW EXECUTE FUNCTION public.enforce_selling_surface_immutability();
CREATE TRIGGER trg_reports_immutable BEFORE UPDATE ON public.reports FOR EACH ROW EXECUTE FUNCTION public.prevent_reports_update();
CREATE TRIGGER user_profiles_search_rev_bump AFTER INSERT OR DELETE OR UPDATE ON public.user_profiles FOR EACH ROW EXECUTE FUNCTION public.user_profiles_bump_users_search_rev();
CREATE TRIGGER users_search_rev_bump BEFORE UPDATE ON public.users FOR EACH ROW EXECUTE FUNCTION public.users_bump_search_rev();
ALTER TABLE ONLY public.addresses
    ADD CONSTRAINT addresses_city_id_fkey FOREIGN KEY (city_id) REFERENCES public.canonical_geographies(code);
ALTER TABLE ONLY public.addresses
    ADD CONSTRAINT addresses_district_id_fkey FOREIGN KEY (district_id) REFERENCES public.canonical_geographies(code);
ALTER TABLE ONLY public.addresses
    ADD CONSTRAINT addresses_province_id_fkey FOREIGN KEY (province_id) REFERENCES public.canonical_geographies(code);
ALTER TABLE ONLY public.addresses
    ADD CONSTRAINT addresses_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.addresses
    ADD CONSTRAINT addresses_village_id_fkey FOREIGN KEY (village_id) REFERENCES public.canonical_geographies(code);
ALTER TABLE ONLY public.appeals
    ADD CONSTRAINT appeals_decision_id_fkey FOREIGN KEY (decision_id) REFERENCES public.decisions(id);
ALTER TABLE ONLY public.auction_bids
    ADD CONSTRAINT auction_bids_auction_id_fkey FOREIGN KEY (auction_id) REFERENCES public.auctions(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.auction_bids
    ADD CONSTRAINT auction_bids_bidder_id_fkey FOREIGN KEY (bidder_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.auctions
    ADD CONSTRAINT auctions_current_winner_id_fkey FOREIGN KEY (current_winner_id) REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.auctions
    ADD CONSTRAINT auctions_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.auctions
    ADD CONSTRAINT auctions_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.auth_refresh_sessions
    ADD CONSTRAINT auth_refresh_sessions_fcm_token_id_fkey FOREIGN KEY (fcm_token_id) REFERENCES public.fcm_tokens(id);
ALTER TABLE ONLY public.auth_refresh_sessions
    ADD CONSTRAINT auth_refresh_sessions_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);
ALTER TABLE ONLY public.bank_accounts
    ADD CONSTRAINT bank_accounts_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.billing_transactions
    ADD CONSTRAINT billing_transactions_payer_id_fkey FOREIGN KEY (payer_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.block_episodes
    ADD CONSTRAINT block_episodes_user_a_fkey FOREIGN KEY (user_a) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.block_episodes
    ADD CONSTRAINT block_episodes_user_b_fkey FOREIGN KEY (user_b) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.block_follow_snapshots
    ADD CONSTRAINT block_follow_snapshots_follower_id_fkey FOREIGN KEY (follower_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.block_follow_snapshots
    ADD CONSTRAINT block_follow_snapshots_following_id_fkey FOREIGN KEY (following_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.canonical_promotion_delivery_events
    ADD CONSTRAINT canonical_delivery_events_contract_id_fkey FOREIGN KEY (contract_id) REFERENCES public.promotion_contracts(id) NOT VALID;
ALTER TABLE ONLY public.canonical_geographies
    ADD CONSTRAINT canonical_geographies_parent_code_fkey FOREIGN KEY (parent_code) REFERENCES public.canonical_geographies(code) ON DELETE RESTRICT;
ALTER TABLE ONLY public.chat_media_assets
    ADD CONSTRAINT chat_media_assets_room_id_fkey FOREIGN KEY (room_id) REFERENCES public.chat_rooms(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.chat_media_assets
    ADD CONSTRAINT chat_media_assets_uploader_id_fkey FOREIGN KEY (uploader_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.chat_message_media_assets
    ADD CONSTRAINT chat_message_media_assets_asset_fkey FOREIGN KEY (media_asset_id) REFERENCES public.chat_media_assets(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.chat_message_media_assets
    ADD CONSTRAINT chat_message_media_assets_msg_fkey FOREIGN KEY (message_id) REFERENCES public.chat_messages(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.chat_message_resource_occurrences
    ADD CONSTRAINT chat_message_resource_occurrences_auction_source_id_fkey FOREIGN KEY (auction_source_id) REFERENCES public.auctions(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.chat_message_resource_occurrences
    ADD CONSTRAINT chat_message_resource_occurrences_for_sale_source_id_fkey FOREIGN KEY (for_sale_source_id) REFERENCES public.for_sales(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.chat_message_resource_occurrences
    ADD CONSTRAINT chat_message_resource_occurrences_message_id_fkey FOREIGN KEY (message_id) REFERENCES public.chat_messages(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.chat_message_resource_occurrences
    ADD CONSTRAINT chat_message_resource_occurrences_order_source_id_fkey FOREIGN KEY (order_source_id) REFERENCES public.orders(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.chat_message_resource_occurrences
    ADD CONSTRAINT chat_message_resource_occurrences_post_source_id_fkey FOREIGN KEY (post_source_id) REFERENCES public.posts(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.chat_message_resource_occurrences
    ADD CONSTRAINT chat_message_resource_occurrences_profile_source_id_fkey FOREIGN KEY (profile_source_id) REFERENCES public.users(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.chat_messages
    ADD CONSTRAINT chat_messages_deleted_by_fkey FOREIGN KEY (deleted_by) REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.chat_messages
    ADD CONSTRAINT chat_messages_room_id_fkey FOREIGN KEY (room_id) REFERENCES public.chat_rooms(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.chat_messages
    ADD CONSTRAINT chat_messages_sender_id_fkey FOREIGN KEY (sender_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.chat_read_states
    ADD CONSTRAINT chat_read_states_last_read_message_id_fkey FOREIGN KEY (last_read_message_id) REFERENCES public.chat_messages(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.chat_read_states
    ADD CONSTRAINT chat_read_states_room_id_fkey FOREIGN KEY (room_id) REFERENCES public.chat_rooms(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.chat_read_states
    ADD CONSTRAINT chat_read_states_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.chat_rooms
    ADD CONSTRAINT chat_rooms_linked_order_id_fkey FOREIGN KEY (linked_order_id) REFERENCES public.orders(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.chat_rooms
    ADD CONSTRAINT chat_rooms_participant_a_fkey FOREIGN KEY (participant_a) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.chat_rooms
    ADD CONSTRAINT chat_rooms_participant_b_fkey FOREIGN KEY (participant_b) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.comment_commerce_references
    ADD CONSTRAINT comment_commerce_references_auction_id_fkey FOREIGN KEY (auction_id) REFERENCES public.auctions(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.comment_commerce_references
    ADD CONSTRAINT comment_commerce_references_comment_id_fkey FOREIGN KEY (comment_id) REFERENCES public.comments(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.comment_commerce_references
    ADD CONSTRAINT comment_commerce_references_for_sale_id_fkey FOREIGN KEY (for_sale_id) REFERENCES public.for_sales(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.comment_likes
    ADD CONSTRAINT comment_likes_comment_id_fkey FOREIGN KEY (comment_id) REFERENCES public.comments(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.comment_likes
    ADD CONSTRAINT comment_likes_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.comment_media
    ADD CONSTRAINT comment_media_comment_id_fkey FOREIGN KEY (comment_id) REFERENCES public.comments(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.comments
    ADD CONSTRAINT comments_author_id_fkey FOREIGN KEY (author_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.comments
    ADD CONSTRAINT comments_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.comments(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.commerce_restrictions
    ADD CONSTRAINT commerce_restrictions_last_violation_id_fkey FOREIGN KEY (last_violation_id) REFERENCES public.commerce_violations(id);
ALTER TABLE ONLY public.commerce_restrictions
    ADD CONSTRAINT commerce_restrictions_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);
ALTER TABLE ONLY public.commerce_violations
    ADD CONSTRAINT commerce_violations_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);
ALTER TABLE ONLY public.decisions
    ADD CONSTRAINT decisions_case_id_fkey FOREIGN KEY (case_id) REFERENCES public.cases(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.decisions
    ADD CONSTRAINT decisions_decided_by_fkey FOREIGN KEY (decided_by) REFERENCES public.users(id);
ALTER TABLE ONLY public.discount_usages
    ADD CONSTRAINT discount_usages_discount_id_fkey FOREIGN KEY (discount_id) REFERENCES public.discounts(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.discount_usages
    ADD CONSTRAINT discount_usages_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.discount_usages
    ADD CONSTRAINT discount_usages_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.discounts
    ADD CONSTRAINT discounts_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.enforcements
    ADD CONSTRAINT enforcements_decision_id_fkey FOREIGN KEY (decision_id) REFERENCES public.decisions(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.escrows
    ADD CONSTRAINT escrows_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.external_product_media
    ADD CONSTRAINT external_product_media_external_product_id_fkey FOREIGN KEY (external_product_id) REFERENCES public.external_products(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.external_product_review_history
    ADD CONSTRAINT external_product_review_history_actor_admin_id_fkey FOREIGN KEY (actor_admin_id) REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.external_product_review_history
    ADD CONSTRAINT external_product_review_history_actor_user_id_fkey FOREIGN KEY (actor_user_id) REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.external_product_review_history
    ADD CONSTRAINT external_product_review_history_external_product_id_fkey FOREIGN KEY (external_product_id) REFERENCES public.external_products(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.external_products
    ADD CONSTRAINT external_products_last_reviewed_by_fkey FOREIGN KEY (last_reviewed_by) REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.external_products
    ADD CONSTRAINT external_products_owner_user_id_fkey FOREIGN KEY (owner_user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.fcm_tokens
    ADD CONSTRAINT fcm_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.auctions
    ADD CONSTRAINT fk_auctions_product FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.negotiation_sessions
    ADD CONSTRAINT fk_negotiation_sessions_for_sale FOREIGN KEY (for_sale_id) REFERENCES public.for_sales(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.orders
    ADD CONSTRAINT fk_orders_shipping_option FOREIGN KEY (shipping_option_id) REFERENCES public.shipping_options(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.orders
    ADD CONSTRAINT fk_orders_shipping_quote FOREIGN KEY (shipping_quote_id) REFERENCES public.shipping_quotes(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.shipping_quotes
    ADD CONSTRAINT fk_shipping_quotes_chat_room FOREIGN KEY (chat_id) REFERENCES public.chat_rooms(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.for_sales
    ADD CONSTRAINT for_sales_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.for_sales
    ADD CONSTRAINT for_sales_recipient_buyer_id_fkey FOREIGN KEY (recipient_buyer_id) REFERENCES public.users(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.for_sales
    ADD CONSTRAINT for_sales_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.ledger_entries
    ADD CONSTRAINT ledger_entries_account_fk FOREIGN KEY (account_id) REFERENCES public.financial_accounts(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.ledger_entries
    ADD CONSTRAINT ledger_entries_transaction_fk FOREIGN KEY (transaction_id) REFERENCES public.ledger_transactions(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.mention_occurrences
    ADD CONSTRAINT mention_occurrences_comment_id_fkey FOREIGN KEY (comment_id) REFERENCES public.comments(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.mention_occurrences
    ADD CONSTRAINT mention_occurrences_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.posts(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.mention_occurrences
    ADD CONSTRAINT mention_occurrences_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.negotiation_price_history
    ADD CONSTRAINT negotiation_price_history_changed_by_user_id_fkey FOREIGN KEY (changed_by_user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.negotiation_price_history
    ADD CONSTRAINT negotiation_price_history_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.negotiation_sessions(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.negotiation_sessions
    ADD CONSTRAINT negotiation_sessions_buyer_id_fkey FOREIGN KEY (buyer_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.negotiation_sessions
    ADD CONSTRAINT negotiation_sessions_chat_room_id_fkey FOREIGN KEY (chat_room_id) REFERENCES public.chat_rooms(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.negotiation_sessions
    ADD CONSTRAINT negotiation_sessions_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.negotiation_sessions
    ADD CONSTRAINT negotiation_sessions_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_recipient_id_fkey FOREIGN KEY (recipient_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.order_items
    ADD CONSTRAINT order_items_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.order_items
    ADD CONSTRAINT order_items_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.order_overdue_reminders
    ADD CONSTRAINT order_overdue_reminders_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id);
ALTER TABLE ONLY public.order_ratings
    ADD CONSTRAINT order_ratings_buyer_id_fkey FOREIGN KEY (buyer_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.order_ratings
    ADD CONSTRAINT order_ratings_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.order_ratings
    ADD CONSTRAINT order_ratings_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.order_shipping_proofs
    ADD CONSTRAINT order_shipping_proofs_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.order_shipping_proofs
    ADD CONSTRAINT order_shipping_proofs_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.orders
    ADD CONSTRAINT orders_buyer_id_fkey FOREIGN KEY (buyer_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.orders
    ADD CONSTRAINT orders_payment_method_code_fkey FOREIGN KEY (payment_method_code) REFERENCES public.payment_methods(method_code);
ALTER TABLE ONLY public.orders
    ADD CONSTRAINT orders_pricing_token_id_fkey FOREIGN KEY (pricing_token_id) REFERENCES public.pricing_tokens(token);
ALTER TABLE ONLY public.orders
    ADD CONSTRAINT orders_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.payment_webhook_events
    ADD CONSTRAINT payment_webhook_events_payment_id_fkey FOREIGN KEY (payment_id) REFERENCES public.payments(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.payments
    ADD CONSTRAINT payments_payment_method_code_fkey FOREIGN KEY (payment_method_code) REFERENCES public.payment_methods(method_code);
ALTER TABLE ONLY public.payments
    ADD CONSTRAINT payments_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.post_hashtags
    ADD CONSTRAINT post_hashtags_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.posts(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.post_likes
    ADD CONSTRAINT post_likes_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.posts(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.post_likes
    ADD CONSTRAINT post_likes_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.post_media
    ADD CONSTRAINT post_media_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.posts(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.post_resource_occurrences
    ADD CONSTRAINT post_resource_occurrences_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES public.users(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.post_resource_occurrences
    ADD CONSTRAINT post_resource_occurrences_auction_source_id_fkey FOREIGN KEY (auction_source_id) REFERENCES public.auctions(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.post_resource_occurrences
    ADD CONSTRAINT post_resource_occurrences_for_sale_source_id_fkey FOREIGN KEY (for_sale_source_id) REFERENCES public.for_sales(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.post_resource_occurrences
    ADD CONSTRAINT post_resource_occurrences_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.posts(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.post_resource_occurrences
    ADD CONSTRAINT post_resource_occurrences_post_source_id_fkey FOREIGN KEY (post_source_id) REFERENCES public.posts(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.post_resource_occurrences
    ADD CONSTRAINT post_resource_occurrences_profile_source_id_fkey FOREIGN KEY (profile_source_id) REFERENCES public.users(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.post_tagged_users
    ADD CONSTRAINT post_tagged_users_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.posts(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.post_tagged_users
    ADD CONSTRAINT post_tagged_users_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.posts
    ADD CONSTRAINT posts_author_id_fkey FOREIGN KEY (author_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.posts
    ADD CONSTRAINT posts_original_author_id_fkey FOREIGN KEY (original_author_id) REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.pricing_tokens
    ADD CONSTRAINT pricing_tokens_shipping_quote_id_fkey FOREIGN KEY (shipping_quote_id) REFERENCES public.shipping_quotes(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.product_shipping_options
    ADD CONSTRAINT product_shipping_options_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.product_shipping_options
    ADD CONSTRAINT product_shipping_options_shipping_option_id_fkey FOREIGN KEY (shipping_option_id) REFERENCES public.shipping_options(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.product_view_events
    ADD CONSTRAINT product_view_events_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.product_view_events
    ADD CONSTRAINT product_view_events_viewer_user_id_fkey FOREIGN KEY (viewer_user_id) REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.products
    ADD CONSTRAINT products_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.products
    ADD CONSTRAINT products_variety_id_fkey FOREIGN KEY (variety_id) REFERENCES public.varieties(id) ON DELETE RESTRICT;
ALTER TABLE ONLY public.promotion_contract_creative_media
    ADD CONSTRAINT promotion_contract_creative_media_asset_id_fkey FOREIGN KEY (asset_id) REFERENCES public.promotion_creative_media_assets(id);
ALTER TABLE ONLY public.promotion_contract_creative_media
    ADD CONSTRAINT promotion_contract_creative_media_creative_id_fkey FOREIGN KEY (creative_id) REFERENCES public.promotion_contract_creatives(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.promotion_contract_creatives
    ADD CONSTRAINT promotion_contract_creatives_contract_id_fkey FOREIGN KEY (contract_id) REFERENCES public.promotion_contracts(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.promotion_contract_creatives
    ADD CONSTRAINT promotion_contract_creatives_invalidated_by_fkey FOREIGN KEY (invalidated_by) REFERENCES public.users(id);
ALTER TABLE ONLY public.promotion_contract_geographies
    ADD CONSTRAINT promotion_contract_geographies_contract_id_fkey FOREIGN KEY (contract_id) REFERENCES public.promotion_contracts(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.promotion_contract_review_history
    ADD CONSTRAINT promotion_contract_review_history_actor_user_id_fkey FOREIGN KEY (actor_user_id) REFERENCES public.users(id);
ALTER TABLE ONLY public.promotion_contract_review_history
    ADD CONSTRAINT promotion_contract_review_history_contract_id_fkey FOREIGN KEY (contract_id) REFERENCES public.promotion_contracts(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.promotion_contract_targets
    ADD CONSTRAINT promotion_contract_targets_contract_id_fkey FOREIGN KEY (contract_id) REFERENCES public.promotion_contracts(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.promotion_contracts
    ADD CONSTRAINT promotion_contracts_allocation_account_id_fkey FOREIGN KEY (allocation_account_id) REFERENCES public.financial_accounts(id);
ALTER TABLE ONLY public.promotion_contracts
    ADD CONSTRAINT promotion_contracts_approved_by_fkey FOREIGN KEY (approved_by) REFERENCES public.users(id);
ALTER TABLE ONLY public.promotion_contracts
    ADD CONSTRAINT promotion_contracts_rejected_by_fkey FOREIGN KEY (rejected_by) REFERENCES public.users(id);
ALTER TABLE ONLY public.promotion_contracts
    ADD CONSTRAINT promotion_contracts_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id);
ALTER TABLE ONLY public.promotion_creative_media_assets
    ADD CONSTRAINT promotion_creative_media_assets_owner_user_id_fkey FOREIGN KEY (owner_user_id) REFERENCES public.users(id);
ALTER TABLE ONLY public.promotion_delivery_tickets
    ADD CONSTRAINT promotion_delivery_tickets_contract_fkey FOREIGN KEY (contract_id) REFERENCES public.promotion_contracts(id);
ALTER TABLE ONLY public.promotion_delivery_tickets
    ADD CONSTRAINT promotion_delivery_tickets_viewer_fkey FOREIGN KEY (viewer_id) REFERENCES public.users(id);
ALTER TABLE ONLY public.promotion_qualified_impressions
    ADD CONSTRAINT promotion_qualified_impressions_allocation_fkey FOREIGN KEY (allocation_account_id) REFERENCES public.financial_accounts(id);
ALTER TABLE ONLY public.promotion_qualified_impressions
    ADD CONSTRAINT promotion_qualified_impressions_contract_fkey FOREIGN KEY (contract_id) REFERENCES public.promotion_contracts(id);
ALTER TABLE ONLY public.promotion_qualified_impressions
    ADD CONSTRAINT promotion_qualified_impressions_ticket_fkey FOREIGN KEY (ticket_id) REFERENCES public.promotion_delivery_tickets(id);
ALTER TABLE ONLY public.refund_evidence
    ADD CONSTRAINT refund_evidence_refund_id_fkey FOREIGN KEY (refund_id) REFERENCES public.refunds(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.refunds
    ADD CONSTRAINT refunds_buyer_id_fkey FOREIGN KEY (buyer_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.refunds
    ADD CONSTRAINT refunds_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.refunds
    ADD CONSTRAINT refunds_reviewed_by_fkey FOREIGN KEY (reviewed_by) REFERENCES public.users(id);
ALTER TABLE ONLY public.refunds
    ADD CONSTRAINT refunds_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.reports
    ADD CONSTRAINT reports_case_id_fkey FOREIGN KEY (case_id) REFERENCES public.cases(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.reports
    ADD CONSTRAINT reports_reporter_id_fkey FOREIGN KEY (reporter_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.resolution_case_events
    ADD CONSTRAINT resolution_case_events_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.resolution_case_events
    ADD CONSTRAINT resolution_case_events_case_id_fkey FOREIGN KEY (case_id) REFERENCES public.resolution_cases(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.resolution_cases
    ADD CONSTRAINT resolution_cases_buyer_id_fkey FOREIGN KEY (buyer_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.resolution_cases
    ADD CONSTRAINT resolution_cases_decided_by_fkey FOREIGN KEY (decided_by) REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.resolution_cases
    ADD CONSTRAINT resolution_cases_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.orders(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.resolution_cases
    ADD CONSTRAINT resolution_cases_refund_id_fkey FOREIGN KEY (refund_id) REFERENCES public.refunds(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.resolution_cases
    ADD CONSTRAINT resolution_cases_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.saved_items
    ADD CONSTRAINT saved_items_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.search_history
    ADD CONSTRAINT search_history_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.seller_monthly_metrics
    ADD CONSTRAINT seller_monthly_metrics_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.seller_profiles(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.seller_profiles
    ADD CONSTRAINT seller_profiles_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.seller_reputation_state
    ADD CONSTRAINT seller_reputation_state_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.seller_subscriptions
    ADD CONSTRAINT seller_subscriptions_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.shipping_city_overrides
    ADD CONSTRAINT shipping_city_overrides_shipping_coverage_id_fkey FOREIGN KEY (shipping_coverage_id) REFERENCES public.shipping_coverages(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.shipping_coverages
    ADD CONSTRAINT shipping_coverages_shipping_option_id_fkey FOREIGN KEY (shipping_option_id) REFERENCES public.shipping_options(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.shipping_options
    ADD CONSTRAINT shipping_options_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.shipping_quotes
    ADD CONSTRAINT shipping_quotes_buyer_id_fkey FOREIGN KEY (buyer_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.shipping_quotes
    ADD CONSTRAINT shipping_quotes_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.shipping_quotes
    ADD CONSTRAINT shipping_quotes_superseded_by_id_fkey FOREIGN KEY (superseded_by_id) REFERENCES public.shipping_quotes(id) ON DELETE SET NULL DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE ONLY public.support_ticket_events
    ADD CONSTRAINT support_ticket_events_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.support_ticket_events
    ADD CONSTRAINT support_ticket_events_ticket_id_fkey FOREIGN KEY (ticket_id) REFERENCES public.support_tickets(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.support_tickets
    ADD CONSTRAINT support_tickets_assigned_admin_id_fkey FOREIGN KEY (assigned_admin_id) REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.support_tickets
    ADD CONSTRAINT support_tickets_chat_room_id_fkey FOREIGN KEY (chat_room_id) REFERENCES public.chat_rooms(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.support_tickets
    ADD CONSTRAINT support_tickets_linked_order_id_fkey FOREIGN KEY (linked_order_id) REFERENCES public.orders(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.support_tickets
    ADD CONSTRAINT support_tickets_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.terms_acceptances
    ADD CONSTRAINT terms_acceptances_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);
ALTER TABLE ONLY public.user_blocks
    ADD CONSTRAINT user_blocks_blocked_id_fkey FOREIGN KEY (blocked_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.user_blocks
    ADD CONSTRAINT user_blocks_blocker_id_fkey FOREIGN KEY (blocker_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.user_capabilities
    ADD CONSTRAINT user_capabilities_granted_by_fkey FOREIGN KEY (granted_by) REFERENCES public.users(id) ON DELETE SET NULL;
ALTER TABLE ONLY public.user_capabilities
    ADD CONSTRAINT user_capabilities_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.user_follows
    ADD CONSTRAINT user_follows_follower_id_fkey FOREIGN KEY (follower_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.user_follows
    ADD CONSTRAINT user_follows_following_id_fkey FOREIGN KEY (following_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.user_mutes
    ADD CONSTRAINT user_mutes_muted_id_fkey FOREIGN KEY (muted_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.user_mutes
    ADD CONSTRAINT user_mutes_muter_id_fkey FOREIGN KEY (muter_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.user_presence
    ADD CONSTRAINT user_presence_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.user_profiles
    ADD CONSTRAINT user_profiles_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.user_verifications
    ADD CONSTRAINT user_verifications_reviewed_by_fkey FOREIGN KEY (reviewed_by) REFERENCES public.users(id);
ALTER TABLE ONLY public.user_verifications
    ADD CONSTRAINT user_verifications_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.user_warnings
    ADD CONSTRAINT user_warnings_decision_id_fkey FOREIGN KEY (decision_id) REFERENCES public.decisions(id);
ALTER TABLE ONLY public.user_warnings
    ADD CONSTRAINT user_warnings_issued_by_fkey FOREIGN KEY (issued_by) REFERENCES public.users(id);
ALTER TABLE ONLY public.user_warnings
    ADD CONSTRAINT user_warnings_revoked_by_fkey FOREIGN KEY (revoked_by) REFERENCES public.users(id);
ALTER TABLE ONLY public.user_warnings
    ADD CONSTRAINT user_warnings_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);
ALTER TABLE ONLY public.verification_documents
    ADD CONSTRAINT verification_documents_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.withdrawals
    ADD CONSTRAINT withdrawals_seller_bank_account_fkey FOREIGN KEY (seller_id, bank_account_id) REFERENCES public.bank_accounts(user_id, id) ON DELETE RESTRICT;

-- Migration-owned seed rows
INSERT INTO public.payment_methods (method_code, display_name, enabled, fee_type, flat_amount_rupiah, percent_bps, min_fee_rupiah, max_fee_rupiah, midtrans_channels, sort_order, created_at, updated_at, rate_source, rate_source_note, merchant_verified_at) VALUES ('bank_transfer', 'Transfer Bank (Virtual Account)', true, 'flat', 4000, 0, NULL, NULL, '{bca_va,bni_va,bri_va,permata_va,other_va}', 10, '2026-12-15 21:32:22.599201+00', '2026-12-15 21:32:22.599201+00', 'public_baseline', 'Public Midtrans pricing checked externally on 2026-07-06. Not HiShumi''s merchant-contract rate.', NULL);
INSERT INTO public.payment_methods (method_code, display_name, enabled, fee_type, flat_amount_rupiah, percent_bps, min_fee_rupiah, max_fee_rupiah, midtrans_channels, sort_order, created_at, updated_at, rate_source, rate_source_note, merchant_verified_at) VALUES ('qris', 'QRIS', true, 'percent', 0, 70, 500, NULL, '{other_qris}', 20, '2026-12-15 21:32:22.599201+00', '2026-12-15 21:32:22.599201+00', 'public_baseline', 'Public Midtrans pricing checked externally on 2026-07-06. Not HiShumi''s merchant-contract rate.', NULL);
INSERT INTO public.payment_methods (method_code, display_name, enabled, fee_type, flat_amount_rupiah, percent_bps, min_fee_rupiah, max_fee_rupiah, midtrans_channels, sort_order, created_at, updated_at, rate_source, rate_source_note, merchant_verified_at) VALUES ('credit_card', 'Kartu Kredit/Debit', true, 'percent_plus_flat', 2000, 290, NULL, NULL, '{credit_card}', 30, '2026-12-15 21:32:22.599201+00', '2026-12-15 21:32:22.599201+00', 'public_baseline', 'Public Midtrans pricing checked externally on 2026-07-06. Not HiShumi''s merchant-contract rate.', NULL);
INSERT INTO public.payment_methods (method_code, display_name, enabled, fee_type, flat_amount_rupiah, percent_bps, min_fee_rupiah, max_fee_rupiah, midtrans_channels, sort_order, created_at, updated_at, rate_source, rate_source_note, merchant_verified_at) VALUES ('dana', 'DANA', true, 'percent', 0, 150, NULL, NULL, '{dana}', 40, '2026-12-15 21:32:22.842101+00', '2026-12-15 21:32:22.842101+00', 'public_baseline', 'DANA''s exact public rate was not in the 2026-07-06 checked Midtrans snapshot; seeded at 1.5% as a same-category e-wallet placeholder (matching GoPay/ShopeePay-tier public pricing). Needs explicit verification before being treated as reliable, even as a baseline.', NULL);
INSERT INTO public.payment_methods (method_code, display_name, enabled, fee_type, flat_amount_rupiah, percent_bps, min_fee_rupiah, max_fee_rupiah, midtrans_channels, sort_order, created_at, updated_at, rate_source, rate_source_note, merchant_verified_at) VALUES ('gopay', 'GoPay', true, 'percent', 0, 150, NULL, NULL, '{gopay}', 50, '2026-12-15 21:32:50.175431+00', '2026-12-15 21:32:50.175431+00', 'public_baseline', 'Public Midtrans pricing placeholder at 1.5% (150 bps) — same e-wallet tier as DANA. Not HiShumi''s merchant-contract rate. Requires explicit owner verification.', NULL);
INSERT INTO public.payment_methods (method_code, display_name, enabled, fee_type, flat_amount_rupiah, percent_bps, min_fee_rupiah, max_fee_rupiah, midtrans_channels, sort_order, created_at, updated_at, rate_source, rate_source_note, merchant_verified_at) VALUES ('ovo', 'OVO', true, 'percent', 0, 150, NULL, NULL, '{ovo}', 60, '2026-12-15 21:32:50.175431+00', '2026-12-15 21:32:50.175431+00', 'public_baseline', 'Public Midtrans pricing placeholder at 1.5% (150 bps) — same e-wallet tier as DANA. Not HiShumi''s merchant-contract rate. Requires explicit owner verification.', NULL);
INSERT INTO public.payment_methods (method_code, display_name, enabled, fee_type, flat_amount_rupiah, percent_bps, min_fee_rupiah, max_fee_rupiah, midtrans_channels, sort_order, created_at, updated_at, rate_source, rate_source_note, merchant_verified_at) VALUES ('shopeepay', 'ShopeePay', true, 'percent', 0, 150, NULL, NULL, '{shopeepay}', 70, '2026-12-15 21:32:50.175431+00', '2026-12-15 21:32:50.175431+00', 'public_baseline', 'Public Midtrans pricing placeholder at 1.5% (150 bps) — same e-wallet tier as DANA. Not HiShumi''s merchant-contract rate. ShopeePay e-wallet only; SPayLater is a separate forbidden channel. Requires explicit owner verification.', NULL);
INSERT INTO public.payment_methods (method_code, display_name, enabled, fee_type, flat_amount_rupiah, percent_bps, min_fee_rupiah, max_fee_rupiah, midtrans_channels, sort_order, created_at, updated_at, rate_source, rate_source_note, merchant_verified_at) VALUES ('convenience_store', 'Indomaret / Alfamart / Alfamidi / DAN+DAN', true, 'flat', 5000, 0, NULL, NULL, '{alfamart,indomaret}', 80, '2026-12-15 21:32:22.842101+00', '2026-12-15 21:32:22.842101+00', 'public_baseline', 'Public Midtrans pricing checked externally on 2026-07-06. Not HiShumi''s merchant-contract rate. Alfamidi and DAN+DAN are served over the same Alfamart Group retail network and are billed through the alfamart Midtrans channel code — there is no separate Midtrans channel code for them.', NULL);
INSERT INTO public.platform_configs (key, value_numeric, value_text, updated_by, updated_at) VALUES ('auction_commission_percent', 4, NULL, NULL, 1782127557);
INSERT INTO public.platform_configs (key, value_numeric, value_text, updated_by, updated_at) VALUES ('for_sale_commission_percent', 4, NULL, NULL, 1782127536);
INSERT INTO public.platform_configs (key, value_numeric, value_text, updated_by, updated_at) VALUES ('promotion_cpm', 7500, NULL, NULL, 1797370364);
INSERT INTO public.platform_configs (key, value_numeric, value_text, updated_by, updated_at) VALUES ('promotion_min_daily_budget', 10000, NULL, NULL, 1797370364);
INSERT INTO public.platform_configs (key, value_numeric, value_text, updated_by, updated_at) VALUES ('promotion_delivery_enabled', NULL, 'disabled', NULL, 1797370364);
INSERT INTO public.platform_configs (key, value_numeric, value_text, updated_by, updated_at) VALUES ('seller_withdrawal_fee_rupiah', 5000, NULL, NULL, 1797370370);
INSERT INTO public.promotion_cutover_freeze (id, frozen, generation, frozen_at, frozen_by, reason, updated_at) VALUES (1, false, 0, NULL, NULL, 'canonical baseline seed', clock_timestamp());
INSERT INTO public.seller_subscription_configs (id, yearly_fee_rupiah, duration_days, renewal_reminder_days, enabled, created_at) VALUES ('a27309fc-586a-4890-a60a-d867db9a03a9', 70000, 365, 7, true, '2026-12-15 21:31:31.260121+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('c450c24a-f6ae-4a5a-8922-7357e34e3d44', 'friendly', 'id', 'Hai, saya Budi dari HiShumi. Ada yang bisa saya bantu? 😊', 1, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('f4f0e465-b44d-478a-88bf-6457811b56d9', 'friendly', 'id', 'Halo! Erna di sini dari HiShumi, siap membantu Anda!', 2, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('21a5e832-47e8-4009-8934-3741bb384a0b', 'friendly', 'id', 'Hi, saya Sari dari HiShumi Support. Bagaimana saya bisa bantu hari ini?', 3, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('d0a31f4d-cb7e-40bd-9f08-1ff877bd880b', 'friendly', 'id', 'Hai! Saya Andi, siap untuk membantu Anda 🌱', 4, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('7b5b5d5c-64bf-4d83-8bb1-aaf23fd952db', 'friendly', 'id', 'Halo, Dewi dari HiShumi Support. Ada kendala yang bisa saya bantu?', 5, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('e292b099-92af-4f8d-8d65-f03d1829172b', 'friendly', 'id', 'Hi! Rudi di sini, ada yang ingin ditanyakan?', 6, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('59dad6d5-34f5-40b3-9a40-f9a702c71903', 'friendly', 'id', 'Hai, saya Lina dari tim HiShumi. Mari saya bantu selesaikan masalah Anda 😊', 7, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('f40b71cb-9d12-42a9-a278-d5e6619ddd5a', 'friendly', 'id', 'Halo! Saya Eko, bagian dari HiShumi Support. Silakan ceritakan kendala Anda!', 8, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('79c55b54-8dee-44c1-bbe7-3140a9721225', 'professional', 'id', 'Selamat {time}, saya Agus dari HiShumi Customer Support. Bagaimana saya dapat membantu Anda?', 1, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('8adaba77-92de-4831-b391-4abbde260c5f', 'professional', 'id', 'Halo, Fitri dari tim HiShumi Support. Terima kasih telah menghubungi kami. Ada yang bisa saya bantu?', 2, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('db208802-3c8a-44c4-8c21-d359e028a98f', 'professional', 'id', 'Salam, saya Hendra dari HiShumi Support Team. Saya siap membantu menyelesaikan masalah Anda.', 3, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('944f633f-74f4-4200-9c3b-4cd57b562a50', 'professional', 'id', 'Selamat {time}, Maya di sini dari HiShumi. Silakan sampaikan kendala yang Anda alami.', 4, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('53823295-e061-4ca4-b877-b531c435f9fe', 'professional', 'id', 'Halo, saya Bambang dari HiShumi Customer Support. Kami siap membantu Anda.', 5, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('ed0b8cc7-ee30-4bb8-b29a-d5e426b3a7ef', 'casual', 'id', 'Hei! Toni di sini dari HiShumi Support 👋 Ada yang bisa dibantu?', 1, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('30428404-75a9-4fce-a257-dae23ada7c41', 'casual', 'id', 'Hi! Saya Dina dari support team. Gimana, ada masalah apa nih?', 2, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('8e78b3dc-8dbe-4ddf-a076-3af24ab9b18f', 'casual', 'id', 'Hai! Riko here, siap bantu kamu! Ada kendala apa? 😊', 3, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('d3f1d63a-6adf-461c-8a3e-52acfde1628e', 'casual', 'id', 'Halo! Yuni dari HiShumi nih, ada yang perlu bantuan?', 4, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('00231d51-9f96-472f-9ff0-79a8c098a5a1', 'casual', 'id', 'Hai, saya Arif! Ada yang bisa aku bantu? 🌱', 5, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('ec1493c9-32b0-4733-bfea-cc72dd5d8208', 'casual', 'id', 'Hi! Nina siap membantu. Ada pertanyaan atau kendala?', 6, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('a2413fe4-646d-4926-9557-cc388d0bda11', 'friendly', 'en', 'Hi, I''m Budi from HiShumi. How can I help you? 😊', 1, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('b82f7fa6-1d87-4312-8035-bae61c946a9f', 'friendly', 'en', 'Hello! Erna here from HiShumi, ready to help you!', 2, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('aa69ae0c-8459-4db9-b4f6-9882787ce440', 'friendly', 'en', 'Hi, I''m Sari from HiShumi Support. How can I help you today?', 3, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('3a35f268-42ec-4af4-b1c7-8d102c5c5ff0', 'friendly', 'en', 'Hi! I''m Andi, ready to help you 🌱', 4, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('51e53e06-39d1-4c64-8036-20237fe1f779', 'friendly', 'en', 'Hello, Dewi from HiShumi Support. Is there an issue I can help with?', 5, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('62547a21-8bd4-4af0-953b-7208a5ebd6cb', 'friendly', 'en', 'Hi! Rudi here, is there anything you''d like to ask?', 6, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('df7a44bf-0bf3-4e25-8f98-68fcb65c1a8e', 'friendly', 'en', 'Hi, I''m Lina from the HiShumi team. Let me help you resolve your issue 😊', 7, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('c22f5462-5384-4cdd-b84f-e3d4392d8b3c', 'friendly', 'en', 'Hello! I''m Eko from HiShumi Support. Please tell me about your issue!', 8, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('dd627c63-4f5f-490c-963c-97a3d7044d90', 'professional', 'en', 'Good {time}, I''m Agus from HiShumi Customer Support. How can I help you?', 1, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('67b5f282-9d35-4853-ad97-2b53e05f1a55', 'professional', 'en', 'Hello, Fitri from the HiShumi Support team. Thank you for contacting us. How can I help?', 2, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('b20e683c-ce5e-4760-a885-7726ef857b58', 'professional', 'en', 'Greetings, I''m Hendra from the HiShumi Support Team. I''m ready to help resolve your issue.', 3, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('8ac43371-0344-4a44-b381-899256e1b84c', 'professional', 'en', 'Good {time}, Maya here from HiShumi. Please describe the issue you''re experiencing.', 4, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('47b1fee5-58f3-4456-96f9-75553d771ce1', 'professional', 'en', 'Hello, I''m Bambang from HiShumi Customer Support. We''re ready to help you.', 5, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('055ab32c-3247-4fa7-8391-c436c492e35e', 'casual', 'en', 'Hey! Toni here from HiShumi Support 👋 Anything I can help with?', 1, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('ec862cf6-ebc4-4683-9994-ddae983b8ef6', 'casual', 'en', 'Hi! I''m Dina from the support team. So, what''s the problem?', 2, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('b4579507-c745-4a3e-93dc-056c821ef66e', 'casual', 'en', 'Hi! Riko here, ready to help you! What''s the issue? 😊', 3, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('65515f5d-5e09-43c9-8e82-3162d09667ba', 'casual', 'en', 'Hello! Yuni from HiShumi, need any help?', 4, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('a7a20a94-6924-454a-9efa-d4fa04e0a226', 'casual', 'en', 'Hi, I''m Arif! Anything I can help with? 🌱', 5, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_greeting_templates (id, tone, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('f0e272bb-f49f-4b6b-a0de-289beae3c439', 'casual', 'en', 'Hi! Nina is ready to help. Any questions or issues?', 6, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('fefd6570-8acd-41a2-be4d-e0dc04b9a43d', 'acknowledgment', 'id', 'Baik, saya cek dulu ya...', 1, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('b660618c-9fc8-4d93-aaca-0a12b4d2b0ad', 'acknowledgment', 'id', 'Mohon tunggu sebentar, saya sedang mengecek...', 2, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('57aa0b4d-f2cb-4932-a84a-6355dd07c76e', 'acknowledgment', 'id', 'Terima kasih infonya, saya akan bantu cek sistemnya', 3, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('b898b5e1-46ac-44de-8c2d-9f65610b3f44', 'acknowledgment', 'id', 'Saya mengerti masalahnya, izinkan saya cek lebih detail', 4, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('05f0c35a-c600-4f23-ada4-229e0493e1bd', 'checking_order', 'id', 'Saya sudah cek order Anda. {details}', 1, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('202fb06b-0897-4788-ac54-9883caf7cf3a', 'checking_order', 'id', 'Berdasarkan data yang saya lihat, {details}', 2, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('fda68dc4-431f-4b4c-89dd-6c7f4eea8afb', 'checking_order', 'id', 'Order dengan ID {orderId} status nya adalah {status}', 3, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('1d1ca4bb-50d4-4a5c-9526-605902c42aae', 'checking_payment', 'id', 'Saya sudah cek transaksi pembayaran Anda...', 1, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('3d09ad21-4766-4f52-85ac-1d179e524a5a', 'checking_payment', 'id', 'Berdasarkan history pembayaran, {details}', 2, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('2b22603c-3803-437f-ad04-ddf18d88f012', 'checking_payment', 'id', 'Pembayaran Anda dengan nominal {amount} sudah kami terima', 3, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('7ae643eb-f337-4259-bef7-5aadf45849ec', 'resolved', 'id', 'Masalahnya sudah diselesaikan. Silakan dicek kembali ya!', 1, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('a7fd5bee-f4ed-4958-98c4-a6358371859f', 'resolved', 'id', 'Sudah saya proses dan seharusnya sudah beres. Bisa dicoba lagi?', 2, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('f9d02e1b-a3c6-46a6-be9a-35a6c8216276', 'resolved', 'id', 'Alhamdulillah sudah selesai. Kalau masih ada kendala, kabari saya lagi ya!', 3, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('1e044dc7-1682-48bf-be0e-c914d444e770', 'follow_up', 'id', 'Ada yang lain yang bisa saya bantu?', 1, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('dfd24088-941a-4636-9a42-4a0df19e2626', 'follow_up', 'id', 'Apakah masih ada yang ingin ditanyakan?', 2, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('81640cb4-e11a-4518-90a9-c8c9a5920730', 'follow_up', 'id', 'Semoga masalahnya sudah teratasi ya. Ada hal lain?', 3, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('0fe1fbc9-df55-4086-bc66-e5ef43bdf10d', 'closing', 'id', 'Terima kasih sudah menghubungi HiShumi! Semoga harimu menyenangkan 🌱', 1, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('c79b6052-e80a-4183-830d-66daecadb106', 'closing', 'id', 'Terima kasih! Jangan ragu hubungi kami lagi jika ada kendala ya.', 2, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('bc91b6b7-6826-4e0d-b866-7335a9f67fcf', 'closing', 'id', 'Senang bisa membantu! Have a great day! 😊', 3, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('a1de474c-6f4c-4ead-9b37-f634b1eaaa38', 'escalation', 'id', 'Untuk kasus ini, saya perlu bantuan tim terkait. Mohon ditunggu ya.', 1, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('b117bc37-6b99-4a8c-8527-819bcd32fe1b', 'escalation', 'id', 'Saya akan eskalasi ke tim yang lebih spesialis handle kasus ini.', 2, true, '2026-12-15 21:33:09.383556+00', '2026-12-15 21:33:09.383556+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('8d77c180-38dd-4c70-a973-bd17d4a7999e', 'acknowledgment', 'en', 'Okay, let me check that first...', 1, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('d986f6d4-cca5-4e6e-acda-5f85d8c6f6d4', 'acknowledgment', 'en', 'Please wait a moment, I''m checking...', 2, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('ea0edcc7-0119-4ff7-b269-4c189d1ddc29', 'acknowledgment', 'en', 'Thanks for the info, I''ll help check the system', 3, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('592381fe-6119-4713-aebe-734446008a4f', 'acknowledgment', 'en', 'I understand the issue, let me look into it in more detail', 4, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('d256b756-bb22-49a6-a27c-9ca0d79383fa', 'checking_order', 'en', 'I''ve checked your order. {details}', 1, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('117aebda-c58f-4d10-9a4d-2fefda51bc8f', 'checking_order', 'en', 'Based on the data I see, {details}', 2, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('1271cbec-52a3-4283-b35c-0228d7014c87', 'checking_order', 'en', 'The order with ID {orderId} has status {status}', 3, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('0fcff833-3125-42b1-891a-697f628a4df7', 'checking_payment', 'en', 'I''ve checked your payment transaction...', 1, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('72506c20-b96a-4296-a5ac-e69016f48b3a', 'checking_payment', 'en', 'Based on the payment history, {details}', 2, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('39db1557-24f7-418a-ae58-a303409bcbfb', 'checking_payment', 'en', 'We''ve received your payment of {amount}', 3, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('e466820c-8cc5-44d0-862a-90e966136c3b', 'resolved', 'en', 'The issue has been resolved. Please check again!', 1, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('651aff40-7ab8-4e71-ae25-0699dcd788f4', 'resolved', 'en', 'I''ve processed it and it should be fixed. Could you try again?', 2, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('5cc82fb6-97f0-498a-a114-c42856262b81', 'resolved', 'en', 'It''s all done. If you still have any issues, let me know!', 3, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('66818bcf-bdfc-4324-a655-f233b909b6e2', 'follow_up', 'en', 'Is there anything else I can help with?', 1, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('bf495299-ea5c-4771-8591-326d6127ad46', 'follow_up', 'en', 'Do you have any other questions?', 2, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('2c12a43c-81ef-4d3d-a0a6-af29e4fbaa8b', 'follow_up', 'en', 'I hope the issue is resolved. Anything else?', 3, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('cd772715-17ee-407b-bb14-1247f2071d13', 'closing', 'en', 'Thank you for contacting HiShumi! Have a great day 🌱', 1, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('3060692b-8e08-4dc3-827b-0f1016f09325', 'closing', 'en', 'Thank you! Don''t hesitate to contact us again if you have any issues.', 2, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('73927566-44b0-4817-a1a8-742a2955994d', 'closing', 'en', 'Glad I could help! Have a great day! 😊', 3, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('12dc3b1c-ff74-484c-9d3c-5f9d3c4d5d32', 'escalation', 'en', 'For this case, I need help from the relevant team. Please wait a moment.', 1, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.support_quick_replies (id, category, locale, body, sort_order, is_active, created_at, updated_at) VALUES ('23bddfd5-f5a4-4137-9dd7-c8e9dca2d8a9', 'escalation', 'en', 'I''ll escalate this to the team that specializes in handling this case.', 2, true, '2026-12-15 21:33:09.926797+00', '2026-12-15 21:33:09.926797+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000001', 'kohaku', 'Kohaku', true, 1, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000002', 'sanke', 'Sanke', true, 2, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000003', 'showa', 'Showa', true, 3, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000004', 'utsurimono', 'Utsurimono', true, 4, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000005', 'bekko', 'Bekko', true, 5, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000006', 'tancho', 'Tancho', true, 6, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000007', 'shiro-utsuri', 'Shiro Utsuri', true, 7, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000008', 'hi-utsuri', 'Hi Utsuri', true, 8, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000009', 'ki-utsuri', 'Ki Utsuri', true, 9, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-00000000000a', 'showa-sanshoku', 'Showa Sanshoku', true, 10, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-00000000000b', 'goshiki', 'Goshiki', true, 11, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-00000000000c', 'koromo', 'Koromo', true, 12, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-00000000000d', 'kawarimono', 'Kawarimono', true, 13, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-00000000000e', 'hikarimuji', 'Hikarimuji', true, 14, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-00000000000f', 'hikarimono', 'Hikarimono', true, 15, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000010', 'ogon', 'Ogon', true, 16, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000011', 'platinum-ogon', 'Platinum Ogon', true, 17, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000012', 'yamabuki-ogon', 'Yamabuki Ogon', true, 18, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000013', 'orenji-ogon', 'Orenji Ogon', true, 19, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000014', 'kujaku', 'Kujaku', true, 20, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000015', 'kikusui', 'Kikusui', true, 21, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000016', 'hariwake', 'Hariwake', true, 22, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000017', 'shusui', 'Shusui', true, 23, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000018', 'asagi', 'Asagi', true, 24, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-000000000019', 'doitsu', 'Doitsu', true, 25, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-00000000001a', 'ghost-koi', 'Ghost Koi', true, 26, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.varieties (id, slug, display_name, is_active, sort_order, created_at, updated_at) VALUES ('10000000-0000-4000-8000-00000000001b', 'butterfly-koi', 'Butterfly Koi', true, 27, '2026-12-15 21:33:03.195286+00', '2026-12-15 21:33:03.195286+00');
INSERT INTO public.platform_configs (key, value_numeric, value_text, updated_by, updated_at)
VALUES ('terms_active_version', NULL, NULL, NULL, EXTRACT(EPOCH FROM NOW())::BIGINT)
ON CONFLICT (key) DO NOTHING;
