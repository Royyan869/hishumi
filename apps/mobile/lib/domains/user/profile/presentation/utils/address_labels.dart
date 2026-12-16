import 'package:flutter/material.dart';
import 'package:hishumi/core/core.dart';

/// Canonical nickname values stay stable on the wire (address data is user
/// data, never UI copy); only their rendered labels are localized.
String addressNicknameLabel(BuildContext context, String? nickname) {
  switch (nickname) {
    case 'Rumah':
      return context.l10n.addressNicknameHome;
    case 'Kantor':
      return context.l10n.addressNicknameOffice;
    case 'Apartemen':
      return context.l10n.addressNicknameApartment;
    case 'Gudang':
      return context.l10n.addressNicknameWarehouse;
    case 'Kost':
      return context.l10n.addressNicknameBoardingHouse;
    case 'Lainnya':
      return context.l10n.addressNicknameOther;
    default:
      return nickname ?? '';
  }
}
