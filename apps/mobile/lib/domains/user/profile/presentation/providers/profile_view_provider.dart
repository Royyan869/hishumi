import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/domains/user/profile/data/mappers/user_api_mapper.dart';
import 'package:hishumi/domains/user/profile/data/profile_providers.dart'
    show userApiDatasourceProvider;
import 'package:hishumi/domains/user/profile/domain/entities/profile_entity.dart';
import 'package:hishumi/domains/user/profile/presentation/providers/address_book_revision_provider.dart';
import 'package:hishumi/domains/user/identity/authentication/domain/entities/auth_user.dart';

/// Combined user/profile snapshot fetched from a single backend request.
///
/// This is the single owner for profile-page hydration so the profile screen
/// can render both identity and cover/profile metadata from one GET.
class ProfileViewData {
  final AuthUser user;
  final ProfileEntity profile;

  const ProfileViewData({required this.user, required this.profile});
}

final profileViewDataProvider = FutureProvider.family<ProfileViewData?, String>(
  (ref, userId) async {
    // The profile snapshot carries `public_origin_line`, which the backend
    // derives from the account's primary address. Watching the address-book
    // revision makes this cache invalidate on every successful address
    // mutation instead of serving a pre-mutation snapshot forever.
    ref.watch(addressBookRevisionProvider);
    final datasource = ref.read(userApiDatasourceProvider);
    final result = await datasource.getUserById(userId);

    return result.fold(
      (error) {
        if (error.contains('not found') || error.contains('404')) {
          return null;
        }
        throw Exception(error);
      },
      (response) {
        return ProfileViewData(
          user: UserApiMapper.toAuthUser(response),
          profile: UserApiMapper.toProfileEntity(response),
        );
      },
    );
  },
);
