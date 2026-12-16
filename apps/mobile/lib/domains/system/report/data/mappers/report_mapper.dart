/// Report Mapper
///
/// Maps between domain entities and DTOs.
library;

import '../../domain/entities/entities.dart';
import '../dto/dto.dart';

// =====================
// Report Mapper
// =====================

/// Mapper for Report entity
class ReportMapper {
  /// Map backend ReportDto to domain Report entity.
  static Report toEntity(ReportDto dto) {
    return Report(
      id: dto.id,
      reporterId: dto.reporterId,
      subjectId: dto.subjectId,
      subjectType: ReportTargetTypeExtension.fromString(dto.subjectType),
      reason: ReportReasonTypeExtension.fromString(dto.reasonCode),
      description: dto.reasonNote,
      caseId: dto.caseId,
      createdAt: dto.createdAt,
      caseProjection: dto.caseProjection != null
          ? ReportCaseProjection(
              id: dto.caseProjection!.id,
              status: dto.caseProjection!.status,
              createdAt: dto.caseProjection!.createdAt,
              closedAt: dto.caseProjection!.closedAt,
            )
          : null,
      decisionProjection: dto.decisionProjection != null
          ? ReportDecisionProjection(
              outcome: dto.decisionProjection!.outcome,
              createdAt: dto.decisionProjection!.createdAt,
            )
          : null,
      targetProjection: dto.targetProjection != null
          ? ReportTargetProjection(
              subjectType: dto.targetProjection!.subjectType,
              subjectId: dto.targetProjection!.subjectId,
              title: dto.targetProjection!.title,
            )
          : null,
    );
  }

  /// Map CreateReportRequest to backend CreateReportRequestDto.
  static CreateReportRequestDto toCreateRequestDto(
    CreateReportRequest request,
  ) {
    return CreateReportRequestDto(
      subjectType: request.subjectType.backendValue,
      subjectId: request.subjectId,
      reasonCode: request.reason.backendValue,
      reasonNote: request.description,
    );
  }
}
