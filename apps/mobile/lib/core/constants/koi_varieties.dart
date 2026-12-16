/// Koi varieties catalog — the ONE authority for variety options in the app.
///
/// Owner decision: the official catalog is the 28-value list below (the set
/// both create forms actually used and the values already persisted on live
/// listings). The former 41-item reference list, its groups/popular maps, and
/// the separate create-form alias were removed as dead/duplicated authority
/// (zero non-form consumers; the referenced VARIETY_KOI.md does not exist in
/// this repository). Backend accepts any non-blank variety string — this list
/// constrains what mobile forms offer, not what storage tolerates.
///
/// Do NOT add/remove entries without an explicit catalog decision covering
/// existing persisted rows.
class KoiVarieties {
  KoiVarieties._();

  /// The official catalog. Both create forms render these options.
  static const List<String> all = [
    'Kohaku',
    'Sanke',
    'Showa',
    'Utsurimono',
    'Bekko',
    'Tancho',
    'Shiro Utsuri',
    'Hi Utsuri',
    'Ki Utsuri',
    'Showa Sanshoku',
    'Goshiki',
    'Koromo',
    'Kawarimono',
    'Hikarimuji',
    'Hikarimono',
    'Ogon',
    'Platinum Ogon',
    'Yamabuki Ogon',
    'Orenji Ogon',
    'Kujaku',
    'Kikusui',
    'Hariwake',
    'Shusui',
    'Asagi',
    'Doitsu',
    'Ghost Koi',
    'Butterfly Koi',
    'Lainnya',
  ];

  /// Validate if a variety name is a member of the official catalog.
  static bool isValid(String variety) {
    return all.contains(variety);
  }

  /// Search varieties by keyword (case-insensitive substring).
  static List<String> search(String keyword) {
    final lowerKeyword = keyword.toLowerCase();
    return all.where((v) => v.toLowerCase().contains(lowerKeyword)).toList();
  }
}
