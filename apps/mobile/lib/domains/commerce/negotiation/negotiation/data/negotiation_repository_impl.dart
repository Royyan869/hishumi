import 'package:hishumi/core/api/api_failure.dart';
import 'package:hishumi/core/common/result.dart';
import '../domain/entities/negotiation.dart';
import '../domain/repositories/negotiation_repository.dart';
import 'dto/negotiation_dto.dart';
import 'mappers/negotiation_mapper.dart';
import 'remote/negotiation_remote_datasource.dart';

/// Implementation of NegotiationRepository
///
/// **Data Layer** - implements domain interface
/// All operations delegate to chat-owned API endpoints.
class NegotiationRepositoryImpl implements NegotiationRepository {
  final NegotiationRemoteDatasource _remote;

  NegotiationRepositoryImpl({required NegotiationRemoteDatasource remote})
    : _remote = remote;

  @override
  Future<Result<Negotiation>> createNegotiation({
    required String chatRoomId,
    required String forSaleId,
    required int price,
    String? note,
  }) async {
    try {
      final request = CreateNegotiationDto(
        forSaleId: forSaleId,
        price: price,
        note: note,
      );
      final dto = await _remote.createNegotiation(
        chatRoomId: chatRoomId,
        request: request,
      );
      return Result.success(
        NegotiationMapper.toEntity(dto, chatRoomId: chatRoomId),
      );
    } catch (e) {
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<Negotiation>> counterOffer({
    required String chatRoomId,
    required String sessionId,
    required int price,
    String? note,
  }) async {
    try {
      final dto = await _remote.counterNegotiation(
        chatRoomId: chatRoomId,
        sessionId: sessionId,
        price: price,
        note: note,
      );
      return Result.success(
        NegotiationMapper.toEntity(dto, chatRoomId: chatRoomId),
      );
    } catch (e) {
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<Negotiation>> acceptOffer({
    required String chatRoomId,
    required String sessionId,
  }) async {
    try {
      final dto = await _remote.acceptNegotiation(
        chatRoomId: chatRoomId,
        sessionId: sessionId,
      );
      return Result.success(
        NegotiationMapper.toEntity(dto, chatRoomId: chatRoomId),
      );
    } catch (e) {
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<Negotiation>> cancelNegotiation({
    required String chatRoomId,
    required String sessionId,
  }) async {
    try {
      final dto = await _remote.cancelNegotiation(
        chatRoomId: chatRoomId,
        sessionId: sessionId,
      );
      return Result.success(
        NegotiationMapper.toEntity(dto, chatRoomId: chatRoomId),
      );
    } catch (e) {
      return Result.error(ApiFailure.unknown.name);
    }
  }

  @override
  Future<Result<Negotiation?>> getNegotiation({
    required String chatRoomId,
  }) async {
    try {
      final dto = await _remote.getNegotiation(chatRoomId: chatRoomId);
      if (dto == null) {
        return Result.success(null);
      }
      return Result.success(
        NegotiationMapper.toEntity(dto, chatRoomId: chatRoomId),
      );
    } catch (e) {
      return Result.error(ApiFailure.unknown.name);
    }
  }
}
