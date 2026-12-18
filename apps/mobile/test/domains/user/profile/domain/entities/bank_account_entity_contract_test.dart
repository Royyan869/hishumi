import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/user/profile/domain/entities/bank_account_entity.dart';

Map<String, dynamic> _wireAccount({
  Object? status = 'pending_review',
  Object? canSetPrimary = true,
  bool isDefault = false,
}) => <String, dynamic>{
  'id': 'bank-1',
  'bank_name': 'Bank Central Asia',
  'bank_code': 'BCA',
  'account_number': '******7890',
  'account_holder_name': 'Seller One',
  'is_default': isDefault,
  'status': status,
  'can_set_primary': canSetPrimary,
  'created_at': '2026-08-01T10:00:00Z',
  'updated_at': '2026-08-02T11:00:00Z',
};

void main() {
  group('BankAccountStatusExtension.parse', () {
    test('parses all four canonical statuses explicitly', () {
      expect(
        BankAccountStatusExtension.parse('pending_review'),
        BankAccountStatus.pendingReview,
      );
      expect(
        BankAccountStatusExtension.parse('approved'),
        BankAccountStatus.approved,
      );
      expect(
        BankAccountStatusExtension.parse('rejected'),
        BankAccountStatus.rejected,
      );
      expect(
        BankAccountStatusExtension.parse('deleted'),
        BankAccountStatus.deleted,
      );
    });

    test('unknown status throws instead of becoming pendingReview', () {
      expect(
        () => BankAccountStatusExtension.parse('frozen'),
        throwsFormatException,
      );
    });

    test('null and empty statuses fail explicitly', () {
      expect(
        () => BankAccountStatusExtension.parse(null),
        throwsFormatException,
      );
      expect(() => BankAccountStatusExtension.parse(''), throwsFormatException);
      expect(
        () => BankAccountStatusExtension.parse('   '),
        throwsFormatException,
      );
    });
  });

  group('BankAccountEntity.fromMap contract', () {
    test('maps canonical status and backend capability fields', () {
      final entity = BankAccountEntity.fromMap(
        _wireAccount(status: 'pending_review', canSetPrimary: true),
      );
      expect(entity.status, BankAccountStatus.pendingReview);
      expect(entity.canSetPrimary, isTrue);
      expect(entity.isDefault, isFalse);
      expect(entity.accountNumber, '******7890');
    });

    test('does not fabricate capability when backend field is absent', () {
      final map = _wireAccount()..remove('can_set_primary');
      final entity = BankAccountEntity.fromMap(map);
      expect(entity.canSetPrimary, isFalse);
    });

    test('unknown, null, and empty status fail at DTO boundary', () {
      expect(
        () => BankAccountEntity.fromMap(_wireAccount(status: 'unknown')),
        throwsFormatException,
      );
      expect(
        () => BankAccountEntity.fromMap(_wireAccount(status: null)),
        throwsFormatException,
      );
      expect(
        () => BankAccountEntity.fromMap(_wireAccount(status: '')),
        throwsFormatException,
      );
    });
  });
}
