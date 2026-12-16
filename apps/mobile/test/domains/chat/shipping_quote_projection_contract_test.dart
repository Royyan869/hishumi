// SHIPPING QUOTE → CONVERSATION PROJECTION CONTRACT (Layer 1B).
//
// The backend projects a viewer-scoped actionability envelope onto a
// shipping-quote message. The mobile chain must carry it
// JSON → DTO → mapper → domain VERBATIM and must NEVER recompute quote
// lifecycle (status/isActive) or buyer eligibility itself.

import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/chat/chat/data/dto/message_dto.dart';
import 'package:hishumi/domains/chat/chat/data/mappers/chat_mapper.dart';

Map<String, dynamic> _messageJson({
  required String status,
  String? lifecycle,
  bool? isCurrent,
  bool? viewerActionable,
  Map<String, dynamic>? projectionOverride,
}) {
  final json = <String, dynamic>{
    'id': 'm1',
    'chat_room_id': 'room-1',
    'sender_id': 'seller-1',
    'post': '',
    'message_type': 'shipping_quote',
    'status': 'sent',
    'created_at': '2026-06-01T00:00:00.000Z',
    'attachment_json': {
      'type': 'shipping_quote',
      'data': {
        'offer_id': 'offer-1',
        'linked_item_id': 'for-sale-1',
        'linked_item_type': 'forSale',
        'transport_type': 'train',
        'courier_name': 'Bus Kencana',
        'rate': 25000,
        'status': status,
        'seller_id': 'seller-1',
      },
    },
  };
  if (projectionOverride != null) {
    json['shipping_quote_projection'] = projectionOverride;
  } else if (lifecycle != null ||
      isCurrent != null ||
      viewerActionable != null) {
    json['shipping_quote_projection'] = {
      'lifecycle': ?lifecycle,
      'is_current': ?isCurrent,
      'viewer_actionable': ?viewerActionable,
    };
  }
  return json;
}

void main() {
  test('JSON → DTO preserves the viewer-scoped projection verbatim', () {
    final dto = MessageDto.fromJson(
      _messageJson(
        status: 'ACTIVE',
        lifecycle: 'active',
        isCurrent: true,
        viewerActionable: true,
      ),
    );
    final projection = dto.shippingQuoteProjection;
    expect(projection, isNotNull);
    expect(projection!.lifecycle, 'active');
    expect(projection.isCurrent, isTrue);
    expect(projection.viewerActionable, isTrue);
  });

  test(
    'mapper carries the projection onto the shipping quote domain model',
    () {
      final dto = MessageDto.fromJson(
        _messageJson(
          status: 'ACTIVE',
          lifecycle: 'active',
          isCurrent: true,
          viewerActionable: true,
        ),
      );
      final message = ChatMapper.messageToDomain(dto);
      final attachment = message.shippingQuote;
      expect(attachment, isNotNull);
      expect(attachment!.lifecycle, 'active');
      expect(attachment.isCurrent, isTrue);
      expect(attachment.viewerActionable, isTrue);
    },
  );

  test('NEGATIVE: actionability is NOT recomputed from embedded status '
      '(status ACTIVE but projection says not actionable)', () {
    final dto = MessageDto.fromJson(
      _messageJson(
        status: 'ACTIVE',
        lifecycle: 'expired',
        isCurrent: true,
        viewerActionable: false,
      ),
    );
    final attachment = ChatMapper.messageToDomain(dto).shippingQuote!;
    // The embedded status says ACTIVE, yet the attachment must carry the
    // read-time lifecycle and stay not-actionable: only Commerce decides.
    expect(attachment.status, 'ACTIVE');
    expect(attachment.lifecycle, 'expired');
    expect(attachment.isCurrent, isTrue);
    expect(attachment.viewerActionable, isFalse);
  });

  test('NEGATIVE: projection is carried verbatim, not re-derived from status '
      '(status USED but projection says active/actionable)', () {
    final dto = MessageDto.fromJson(
      _messageJson(
        status: 'USED',
        lifecycle: 'active',
        isCurrent: true,
        viewerActionable: true,
      ),
    );
    final attachment = ChatMapper.messageToDomain(dto).shippingQuote!;
    expect(attachment.status, 'USED');
    expect(attachment.lifecycle, 'active');
    expect(attachment.isCurrent, isTrue);
    expect(attachment.viewerActionable, isTrue);
  });

  test('absent projection does not invent actionability or lifecycle', () {
    final dto = MessageDto.fromJson(_messageJson(status: 'ACTIVE'));
    expect(dto.shippingQuoteProjection, isNull);
    final attachment = ChatMapper.messageToDomain(dto).shippingQuote!;
    expect(attachment.lifecycle, isNull);
    expect(attachment.isCurrent, isFalse);
    expect(attachment.viewerActionable, isFalse);
  });

  test('NEGATIVE: missing is_current/viewer_actionable is fail-closed', () {
    final dto = MessageDto.fromJson(
      _messageJson(
        status: 'ACTIVE',
        projectionOverride: {'lifecycle': 'expired'},
      ),
    );

    final projection = dto.shippingQuoteProjection;
    expect(projection, isNotNull);
    expect(projection!.lifecycle, 'expired');
    expect(projection.isCurrent, isFalse);
    expect(projection.viewerActionable, isFalse);

    final attachment = ChatMapper.messageToDomain(dto).shippingQuote!;
    expect(attachment.lifecycle, 'expired');
    expect(attachment.isCurrent, isFalse);
    expect(attachment.viewerActionable, isFalse);
  });

  test('NEGATIVE: wrong boolean types are fail-closed, not a crash', () {
    final dto = MessageDto.fromJson(
      _messageJson(
        status: 'ACTIVE',
        projectionOverride: {
          'lifecycle': 'active',
          'is_current': 'yes',
          'viewer_actionable': 1,
        },
      ),
    );

    final projection = dto.shippingQuoteProjection!;
    expect(projection.lifecycle, 'active');
    expect(projection.isCurrent, isFalse);
    expect(projection.viewerActionable, isFalse);
  });

  test('NEGATIVE: missing lifecycle is null, never inferred active', () {
    final dto = MessageDto.fromJson(
      _messageJson(
        status: 'ACTIVE',
        projectionOverride: {'is_current': true, 'viewer_actionable': true},
      ),
    );

    expect(dto.shippingQuoteProjection!.lifecycle, isNull);
    final attachment = ChatMapper.messageToDomain(dto).shippingQuote!;
    expect(attachment.lifecycle, isNull);
  });

  test('NEGATIVE: unknown lifecycle is not converted into active', () {
    final dto = MessageDto.fromJson(
      _messageJson(
        status: 'ACTIVE',
        projectionOverride: {
          'lifecycle': 'mystery',
          'is_current': false,
          'viewer_actionable': false,
        },
      ),
    );

    final attachment = ChatMapper.messageToDomain(dto).shippingQuote!;
    expect(attachment.lifecycle, 'mystery');
    expect(attachment.viewerActionable, isFalse);
  });
}
