// ONE ADDRESS-LINE RULE
//
// The live address book and the immutable order snapshot must render through
// the same ordering rule. A divergence here means two "full addresses" for the
// same place depending on which surface you are looking at.
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/entities/shipping_info.dart';
import 'package:hishumi/domains/commerce/transaction/order/domain/entities/shipping_types.dart';
import 'package:hishumi/domains/user/profile/domain/entities/address_entity.dart';
import 'package:hishumi/shared/helpers/address_line_formatter.dart';
import 'package:hishumi/shared/models/wilayah_models.dart';

AddressEntity _address() => AddressEntity(
  id: 'a',
  userId: 'u',
  nickname: 'Rumah',
  province: const Province(id: '35', name: 'Jawa Timur'),
  city: const City(id: '3578', name: 'Surabaya', provinceId: '35'),
  district: const District(id: '357801', name: 'Gubeng', cityId: '3578'),
  village: const Village(
    id: '3578011001',
    name: 'Airlangga',
    districtId: '357801',
  ),
  streetAddress: 'Jl. Melati No. 12',
  postalCode: '60286',
  isPrimary: true,
  createdAt: DateTime.utc(2026, 8, 1),
  updatedAt: DateTime.utc(2026, 8, 1),
);

ShippingInfo _snapshot() => const ShippingInfo(
  recipientName: 'Budi',
  phone: '0812',
  address: 'Jl. Melati No. 12',
  provinceName: 'Jawa Timur',
  cityName: 'Surabaya',
  districtName: 'Gubeng',
  villageName: 'Airlangga',
  postalCode: '60286',
  method: ShippingMethod.custom,
  shippingCost: 10000,
);

void main() {
  test('active address and order snapshot render the same line', () {
    expect(
      _address().fullAddress,
      'Jl. Melati No. 12, Airlangga, Gubeng, Surabaya, Jawa Timur 60286',
    );
    expect(_snapshot().fullAddress, _address().fullAddress);
  });

  test('missing parts never leave dangling separators', () {
    expect(
      formatAddressLine(
        streetAddress: 'Jl. Melati No. 12',
        cityName: 'Surabaya',
        provinceName: 'Jawa Timur',
      ),
      'Jl. Melati No. 12, Surabaya, Jawa Timur',
    );
    expect(
      formatAddressLine(
        streetAddress: 'Jl. Melati No. 12',
        postalCode: '60286',
      ),
      'Jl. Melati No. 12, 60286',
    );
  });
}
