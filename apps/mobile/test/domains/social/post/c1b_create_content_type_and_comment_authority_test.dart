import 'dart:io';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/generated/app_localizations.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/social/post/presentation/screens/create_post_screen.dart';
import 'package:hishumi/domains/social/post/data/dto/post_dto.dart';
import 'package:hishumi/domains/social/post/presentation/widgets/create_post/post_type_visibility_header.dart';

class _FakeAuthController extends AuthController {
  _FakeAuthController(this._state);

  final AuthState _state;

  @override
  AuthState build() => _state;
}

AuthUser _authUser() {
  return AuthUser(
    id: 'user-1',
    createdAt: DateTime.utc(2026, 7, 23),
    updatedAt: DateTime.utc(2026, 7, 23),
    email: 'user-1@example.com',
    username: 'creator',
    isEmailVerified: true,
    roles: const [UserRole.user],
    provider: AuthProvider.email,
  );
}

/// C1B negative contracts for create-content UI and DTO serialization.
void main() {
  group('PostVisibilityHeader contract', () {
    Widget wrap() {
      return MaterialApp(
        locale: const Locale('id'),
        localizationsDelegates: AppLocalizations.localizationsDelegates,
        supportedLocales: AppLocalizations.supportedLocales,
        home: Scaffold(
          body: PostVisibilityHeader(
            authenticatedUser: null,
            postVisibility: 'Public',
            onVisibilityChanged: (_) {},
          ),
        ),
      );
    }

    testWidgets('has no Post/Request type selector and no comments toggle', (
      tester,
    ) async {
      await tester.pumpWidget(wrap());
      await tester.pump();

      expect(find.text('Post'), findsNothing);
      expect(find.text('Request'), findsNothing);
      expect(find.text('Comments'), findsNothing);
      expect(find.byType(Switch), findsNothing);
      expect(find.text('Public'), findsOneWidget);
    });
  });

  group('CreatePostScreen constructor contract', () {
    test('constructor accepts no content-type parameter', () {
      const screen = CreatePostScreen();
      expect(screen, isA<CreatePostScreen>());
    });

    test('source exposes no type/initialType parameter', () {
      final source = File(
        'lib/domains/social/post/presentation/screens/create_post_screen.dart',
      ).readAsStringSync();

      expect(source, isNot(contains('initialType')));
      expect(source, isNot(contains('ContentType.post')));
      expect(source, isNot(contains('ContentType.request')));
    });
  });

  group('CreatePostScreen universal composer contract', () {
    Widget wrap() {
      return ProviderScope(
        overrides: [
          authControllerProvider.overrideWith(
            () => _FakeAuthController(
              AuthState.authenticated(_authUser(), emailVerified: true),
            ),
          ),
        ],
        child: const MaterialApp(
          locale: const Locale('id'),
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          home: CreatePostScreen(),
        ),
      );
    }

    testWidgets('renders the generic create-content shell', (tester) async {
      await tester.pumpWidget(wrap());
      await tester.pumpAndSettle();

      expect(find.text('Buat Postingan'), findsOneWidget);
      expect(find.text('Post'), findsNothing);
      expect(find.text('Request'), findsNothing);
      expect(find.text('Comments'), findsNothing);
    });

    testWidgets('does not expose legacy link picker text', (tester) async {
      await tester.pumpWidget(wrap());
      await tester.pumpAndSettle();

      expect(find.text('Produk Dijual'), findsNothing);
      expect(find.text('Link'), findsNothing);
      expect(find.text('Lelang'), findsNothing);
    });
  });

  group('CreatePostDto serialization', () {
    test('has no type field and omits allow_comments', () {
      const dto = CreatePostDto(post: 'hello');
      final json = dto.toJson();

      expect(json.containsKey('type'), isFalse);
      expect(json.containsKey('allow_comments'), isFalse);
    });
  });

  group('UpdatePostDto serialization', () {
    test('omits allow_comments and legacy write-only identity fields', () {
      const dto = UpdatePostDto(post: 'updated');
      final json = dto.toJson();

      expect(json.containsKey('allow_comments'), isFalse);
      expect(json.containsKey('share_reference'), isFalse);
      expect(json.containsKey('resource_occurrence'), isFalse);
      expect(json.containsKey('targetType'), isFalse);
      expect(json.containsKey('targetId'), isFalse);
      expect(json.containsKey('preview'), isFalse);
    });
  });
}
