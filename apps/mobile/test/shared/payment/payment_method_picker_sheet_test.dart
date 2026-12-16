import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/common/types/payment_types.dart';
import 'package:hishumi/domains/finance/transaction/payment/domain/entities/payment.dart';
import 'package:hishumi/domains/finance/transaction/payment/presentation/widgets/payment_method_picker_sheet.dart';
import 'package:hishumi/shared/shared.dart';
import 'package:hishumi/generated/app_localizations.dart';

const _methods = <PaymentMethodOption>[
  PaymentMethodOption(
    methodCode: 'bank_transfer',
    displayName: 'Transfer Bank',
    buyerPaymentFeeAmount: 4000,
    totalPayableAmount: 1234000,
  ),
  PaymentMethodOption(
    methodCode: 'credit_card',
    displayName: 'Kartu Kredit/Debit Internasional dengan Cicilan',
    buyerPaymentFeeAmount: 12345,
    totalPayableAmount: 1246345,
  ),
  PaymentMethodOption(
    methodCode: 'qris',
    displayName: 'QRIS',
    buyerPaymentFeeAmount: 0,
    totalPayableAmount: 1230000,
  ),
];

class _PickerHost extends StatefulWidget {
  const _PickerHost({this.methods = _methods});

  final List<PaymentMethodOption> methods;

  @override
  State<_PickerHost> createState() => _PickerHostState();
}

class _PickerHostState extends State<_PickerHost> {
  String? picked;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ElevatedButton(
              onPressed: () async {
                final code = await PaymentMethodPickerSheet.show(
                  context,
                  methods: widget.methods,
                  selectedMethodCode: 'credit_card',
                );
                if (!mounted) return;
                setState(() => picked = code);
              },
              child: const Text('OPEN_PICKER'),
            ),
            Text('PICKED:${picked ?? 'none'}'),
          ],
        ),
      ),
    );
  }
}

Future<void> _openPicker(
  WidgetTester tester, {
  List<PaymentMethodOption> methods = _methods,
}) async {
  tester.view.physicalSize = const Size(320, 900);
  tester.view.devicePixelRatio = 1.0;
  addTearDown(() {
    tester.view.resetPhysicalSize();
    tester.view.resetDevicePixelRatio();
  });

  await tester.pumpWidget(
    MaterialApp(
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      locale: const Locale('id'),
      home: _PickerHost(methods: methods),
    ),
  );
  await tester.tap(find.text('OPEN_PICKER'));
  await tester.pumpAndSettle();
}

void main() {
  group('PaymentMethodPickerSheet — one presentation standard', () {
    testWidgets('renders category icon, name, fee and selection state', (
      tester,
    ) async {
      await _openPicker(tester);

      expect(find.byType(PaymentMethodIcon), findsNWidgets(_methods.length));
      expect(find.byIcon(Icons.account_balance), findsOneWidget);
      expect(find.byIcon(Icons.credit_card), findsOneWidget);
      expect(find.byIcon(Icons.qr_code), findsOneWidget);
      expect(find.text('Biaya layanan Rp 4.000'), findsOneWidget);
      expect(find.text('Biaya layanan Rp 12.345'), findsOneWidget);
      expect(find.text('Tanpa biaya layanan'), findsOneWidget);
      // The preselected row keeps the canonical selection indicator.
      expect(find.byIcon(Icons.check_circle), findsOneWidget);
      // No brand image/asset is rendered.
      expect(find.byType(Image), findsNothing);
    });

    testWidgets('long method names wrap without overflow or truncation', (
      tester,
    ) async {
      await _openPicker(tester);

      const longName = 'Kartu Kredit/Debit Internasional dengan Cicilan';
      expect(find.text(longName), findsOneWidget);
      expect(
        tester.takeException(),
        isNull,
        reason: 'a long method name must never overflow the option row',
      );
      final size = tester.getSize(find.text(longName));
      expect(
        size.height,
        greaterThan(24),
        reason: 'the long name must wrap, not be clipped or ellipsized',
      );
    });

    testWidgets('the transaction total is not repeated on every method row', (
      tester,
    ) async {
      await _openPicker(tester);

      // The backend totals exist on the options but belong to the summary.
      expect(find.textContaining('1.234.000'), findsNothing);
      expect(find.textContaining('1.246.345'), findsNothing);
      expect(find.textContaining('1.230.000'), findsNothing);
    });

    testWidgets('no percentage is invented when the wire has no rate/basis', (
      tester,
    ) async {
      await _openPicker(tester);
      expect(find.textContaining('%'), findsNothing);
    });

    testWidgets('renders the backend-authored fee disclosure verbatim', (
      tester,
    ) async {
      const label = '1,5% dari Rp110.000 (min Rp500)';
      await _openPicker(
        tester,
        methods: const [
          PaymentMethodOption(
            methodCode: 'qris',
            displayName: 'QRIS',
            buyerPaymentFeeAmount: 1650,
            totalPayableAmount: 111650,
            feeDisclosure: PaymentFeeDisclosure(
              feeType: 'percent',
              percentBps: 150,
              flatAmountRupiah: 0,
              minFeeRupiah: 500,
              maxFeeRupiah: null,
              feeBaseAmount: 110000,
              rateSource: 'public_baseline',
              label: label,
            ),
          ),
        ],
      );

      expect(find.text('Biaya layanan Rp 1.650'), findsOneWidget);
      expect(find.text(label), findsOneWidget);
      expect(find.textContaining('% dari'), findsOneWidget);
    });

    testWidgets('picking a method returns its canonical method_code', (
      tester,
    ) async {
      await _openPicker(tester);

      await tester.tap(find.text('QRIS'));
      await tester.pumpAndSettle();

      expect(find.text('PICKED:qris'), findsOneWidget);
    });
  });

  group('PaymentMethodFeeText — fee disclosure contract', () {
    Future<void> pumpFee(
      WidgetTester tester, {
      required int amount,
      String? percentageLabel,
    }) async {
      await tester.pumpWidget(
        MaterialApp(
          localizationsDelegates: AppLocalizations.localizationsDelegates,
          supportedLocales: AppLocalizations.supportedLocales,
          locale: const Locale('id'),
          home: Scaffold(
            body: PaymentMethodFeeText(
              amount: amount,
              percentageLabel: percentageLabel,
            ),
          ),
        ),
      );
    }

    testWidgets('flat/unknown-rate fee renders nominal only', (tester) async {
      await pumpFee(tester, amount: 4000);
      expect(find.text('Biaya layanan Rp 4.000'), findsOneWidget);
      expect(find.textContaining('%'), findsNothing);
    });

    testWidgets('an authoritative rate+basis label renders as secondary', (
      tester,
    ) async {
      await pumpFee(
        tester,
        amount: 4000,
        percentageLabel: '0,4% dari subtotal yang memenuhi ketentuan fee',
      );
      expect(find.text('Biaya layanan Rp 4.000'), findsOneWidget);
      expect(
        find.text('0,4% dari subtotal yang memenuhi ketentuan fee'),
        findsOneWidget,
      );
    });

    testWidgets('zero fee is stated explicitly and suppresses a rate line', (
      tester,
    ) async {
      await pumpFee(
        tester,
        amount: 0,
        percentageLabel: '0,4% dari subtotal yang memenuhi ketentuan fee',
      );
      expect(find.text('Tanpa biaya layanan'), findsOneWidget);
      expect(find.textContaining('%'), findsNothing);
    });
  });
}
