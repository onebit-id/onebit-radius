package httpapi

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// rekapRefs are the cells of one recap sheet that the summary sheet links to.
type rekapRefs struct {
	Sheet       string
	Received    string // total penerimaan setelah penyesuaian
	Bhp         string
	HakIsp      string
	HakReseller string
	Count       int
}

type resellerRecap struct {
	Settings RekapSettings
	Rows     []rekapRow
}

type rekapStyles struct {
	title, bold, plain, sectionA, section, head     int
	cellC, cellL, cellRp, cellDate, totalL, totalRp int
	recL, recRp, recRpBold, recPctInt, recPctDec    int
}

func newRekapStyles(f *excelize.File) rekapStyles {
	rp := `"Rp"\ #,##0`
	dateFmt := "dd/mm/yyyy"
	pctInt := "0%"
	pctDec := "0.00%"
	thin := []excelize.Border{
		{Type: "left", Color: "000000", Style: 1}, {Type: "right", Color: "000000", Style: 1},
		{Type: "top", Color: "000000", Style: 1}, {Type: "bottom", Color: "000000", Style: 1},
	}
	font := func(bold bool, color string, size float64) *excelize.Font {
		return &excelize.Font{Family: "Calibri", Size: size, Bold: bold, Color: color}
	}
	fill := func(c string) excelize.Fill { return excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{c}} }
	st := func(s *excelize.Style) int {
		id, _ := f.NewStyle(s)
		return id
	}
	return rekapStyles{
		title: st(&excelize.Style{Font: font(true, "FFFFFF", 14), Fill: fill("1F4E78"),
			Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"}}),
		bold:     st(&excelize.Style{Font: font(true, "000000", 11)}),
		plain:    st(&excelize.Style{Font: font(false, "000000", 11)}),
		sectionA: st(&excelize.Style{Font: font(true, "000000", 11), Fill: fill("ACB9CA")}),
		section:  st(&excelize.Style{Font: font(true, "FFFFFF", 11), Fill: fill("0070C0")}),
		head: st(&excelize.Style{Font: font(true, "FFFFFF", 11), Fill: fill("2F5597"), Border: thin,
			Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true}}),
		cellC: st(&excelize.Style{Font: font(false, "000000", 11), Border: thin,
			Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"}}),
		cellL: st(&excelize.Style{Font: font(false, "000000", 11), Border: thin,
			Alignment: &excelize.Alignment{Vertical: "center", WrapText: true}}),
		cellRp: st(&excelize.Style{Font: font(false, "000000", 11), Border: thin, CustomNumFmt: &rp}),
		cellDate: st(&excelize.Style{Font: font(false, "000000", 11), Border: thin, CustomNumFmt: &dateFmt,
			Alignment: &excelize.Alignment{Horizontal: "center"}}),
		totalL: st(&excelize.Style{Font: font(true, "FFFFFF", 11), Fill: fill("2F5597"), Border: thin,
			Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center"}}),
		totalRp:   st(&excelize.Style{Font: font(true, "FFFFFF", 11), Fill: fill("2F5597"), Border: thin, CustomNumFmt: &rp}),
		recL:      st(&excelize.Style{Font: font(false, "000000", 11), Border: thin}),
		recRp:     st(&excelize.Style{Font: font(false, "000000", 11), Border: thin, CustomNumFmt: &rp}),
		recRpBold: st(&excelize.Style{Font: font(true, "000000", 11), Border: thin, CustomNumFmt: &rp}),
		recPctInt: st(&excelize.Style{Font: font(false, "000000", 11), Border: thin, CustomNumFmt: &pctInt}),
		recPctDec: st(&excelize.Style{Font: font(false, "000000", 11), Border: thin, CustomNumFmt: &pctDec}),
	}
}

func finishWorkbook(f *excelize.File) {
	fullCalc := true
	_ = f.SetCalcProps(&excelize.CalcPropsOptions{FullCalcOnLoad: &fullCalc})
}

func setPrintLandscape(f *excelize.File, sh string, headerRow int) {
	orient := "landscape"
	paper := 9
	fitW, fitH := 1, 0
	_ = f.SetPageLayout(sh, &excelize.PageLayoutOptions{Orientation: &orient, Size: &paper, FitToWidth: &fitW, FitToHeight: &fitH})
	fitToPage := true
	_ = f.SetSheetProps(sh, &excelize.SheetPropsOptions{FitToPage: &fitToPage})
	_ = f.SetDefinedName(&excelize.DefinedName{Name: "_xlnm.Print_Titles", RefersTo: fmt.Sprintf("%s!$%d:$%d", quoteSheet(sh), headerRow, headerRow), Scope: sh})
	_ = f.SetPanes(sh, &excelize.Panes{Freeze: true, YSplit: headerRow, TopLeftCell: fmt.Sprintf("A%d", headerRow+1), ActivePane: "bottomLeft"})
}

func quoteSheet(name string) string {
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

// buildRekapWorkbook builds the single-reseller workbook.
func buildRekapWorkbook(s RekapSettings, m RekapMonthly, month, reportDate time.Time, rows []rekapRow) (*excelize.File, error) {
	f := excelize.NewFile()
	const sh = "Rekap Bulanan"
	if err := f.SetSheetName("Sheet1", sh); err != nil {
		return nil, err
	}
	if _, err := writeRekapSheet(f, newRekapStyles(f), sh, s, m, month, reportDate, rows); err != nil {
		return nil, err
	}
	finishWorkbook(f)
	return f, nil
}

// buildRekapAllWorkbook builds a summary sheet plus one sheet per reseller.
func buildRekapAllWorkbook(isp IspSettings, m RekapMonthly, month, reportDate time.Time, recaps []resellerRecap) (*excelize.File, error) {
	f := excelize.NewFile()
	const summary = "Ringkasan"
	if err := f.SetSheetName("Sheet1", summary); err != nil {
		return nil, err
	}
	styles := newRekapStyles(f)

	used := map[string]bool{strings.ToLower(summary): true}
	refs := make([]rekapRefs, 0, len(recaps))
	for _, rc := range recaps {
		name := uniqueSheetName(rc.Settings.ResellerName, used)
		if _, err := f.NewSheet(name); err != nil {
			return nil, err
		}
		ref, err := writeRekapSheet(f, styles, name, rc.Settings, m, month, reportDate, rc.Rows)
		if err != nil {
			return nil, err
		}
		refs = append(refs, ref)
	}
	writeSummarySheet(f, styles, summary, isp, month, reportDate, recaps, refs)
	f.SetActiveSheet(0)
	finishWorkbook(f)
	return f, nil
}

// uniqueSheetName makes a valid Excel sheet name: no []:*?/\ , max 31 chars,
// unique (case-insensitive) within the workbook.
func uniqueSheetName(name string, used map[string]bool) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) || r < 32 {
			return '-'
		}
		return r
	}, strings.TrimSpace(name))
	name = strings.Trim(name, "'")
	if name == "" {
		name = "Reseller"
	}
	base := []rune(name)
	if len(base) > 31 {
		base = base[:31]
	}
	candidate := string(base)
	for i := 2; used[strings.ToLower(candidate)]; i++ {
		suffix := fmt.Sprintf(" (%d)", i)
		b := base
		if len(b)+len(suffix) > 31 {
			b = b[:31-len(suffix)]
		}
		candidate = string(b) + suffix
	}
	used[strings.ToLower(candidate)] = true
	return candidate
}

func writeSummarySheet(f *excelize.File, st rekapStyles, sh string, isp IspSettings, month, reportDate time.Time, recaps []resellerRecap, refs []rekapRefs) {
	widths := map[string]float64{"A": 5.14, "B": 34, "C": 14, "D": 20, "E": 18, "F": 18, "G": 18, "H": 12}
	for col, w := range widths {
		_ = f.SetColWidth(sh, col, col, w)
	}
	set := func(cell string, v interface{}, s int) {
		_ = f.SetCellValue(sh, cell, v)
		_ = f.SetCellStyle(sh, cell, cell, s)
	}
	formula := func(cell, fx string, s int) {
		_ = f.SetCellFormula(sh, cell, fx)
		_ = f.SetCellStyle(sh, cell, cell, s)
	}

	_ = f.MergeCell(sh, "A1", "H1")
	set("A1", "RINGKASAN REKAP BULANAN SELURUH RESELLER", st.title)
	_ = f.SetRowHeight(sh, 1, 24)
	set("A3", "ISP: "+isp.IspName, st.bold)
	set("A4", fmt.Sprintf("Periode: %s %d", bulanID[month.Month()], month.Year()), st.bold)
	set("A5", "Tanggal "+indoDate(reportDate), st.bold)

	headers := []string{"No", "Reseller", "Jumlah Transaksi", "Total Penerimaan (Rp)", "BHP & USO (Rp)", "Hak ISP (Rp)", "Total Hak Reseller (Rp)", "% ISP"}
	for i, hd := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 7)
		set(cell, hd, st.head)
	}
	_ = f.SetRowHeight(sh, 7, 30)

	r := 8
	for i, ref := range refs {
		rs := strconv.Itoa(r)
		q := quoteSheet(ref.Sheet) + "!"
		set("A"+rs, i+1, st.cellC)
		set("B"+rs, recaps[i].Settings.ResellerName, st.cellL)
		set("C"+rs, ref.Count, st.cellC)
		formula("D"+rs, q+ref.Received, st.cellRp)
		formula("E"+rs, q+ref.Bhp, st.cellRp)
		formula("F"+rs, q+ref.HakIsp, st.cellRp)
		formula("G"+rs, q+ref.HakReseller, st.cellRp)
		pctStyle := st.recPctInt
		if share := recaps[i].Settings.IspShare; share != math.Trunc(share) {
			pctStyle = st.recPctDec
		}
		set("H"+rs, recaps[i].Settings.IspShare/100, pctStyle)
		r++
	}
	last := r - 1
	if len(refs) == 0 {
		rs := strconv.Itoa(r)
		_ = f.MergeCell(sh, "A"+rs, "H"+rs)
		_ = f.SetCellStyle(sh, "A"+rs, "H"+rs, st.cellC)
		set("A"+rs, "Tidak ada reseller aktif", st.cellC)
		last = r
		r++
	}
	tr := strconv.Itoa(r)
	_ = f.MergeCell(sh, "A"+tr, "B"+tr)
	_ = f.SetCellStyle(sh, "A"+tr, "H"+tr, st.totalL)
	set("A"+tr, "TOTAL", st.totalL)
	for _, col := range []string{"C", "D", "E", "F", "G"} {
		s := st.totalRp
		if col == "C" {
			s = st.totalL
		}
		formula(col+tr, fmt.Sprintf("SUM(%s8:%s%d)", col, col, last), s)
	}
	set(fmt.Sprintf("A%d", r+2), "Penyesuaian/koreksi per reseller diisi langsung di sheet masing-masing reseller; ringkasan ini ikut terhitung ulang.", st.plain)
	setPrintLandscape(f, sh, 7)
}

func writeRekapSheet(f *excelize.File, st rekapStyles, sh string, s RekapSettings, m RekapMonthly, month, reportDate time.Time, rows []rekapRow) (rekapRefs, error) {
	widths := map[string]float64{"A": 5.14, "B": 13.29, "C": 24, "D": 15.57, "E": 15, "F": 23.57, "G": 17.57, "H": 14.43, "I": 15.71}
	for col, wdt := range widths {
		_ = f.SetColWidth(sh, col, col, wdt)
	}
	set := func(cell string, v interface{}, style int) {
		_ = f.SetCellValue(sh, cell, v)
		_ = f.SetCellStyle(sh, cell, cell, style)
	}
	formula := func(cell, fx string, style int) {
		_ = f.SetCellFormula(sh, cell, fx)
		_ = f.SetCellStyle(sh, cell, cell, style)
	}

	// Header
	if err := f.MergeCell(sh, "A1", "I1"); err != nil {
		return rekapRefs{}, err
	}
	set("A1", s.Title, st.title)
	_ = f.SetRowHeight(sh, 1, 24)

	recapNo := strings.TrimSpace(m.RecapNumber)
	if recapNo == "" {
		prefix := strings.TrimRight(strings.TrimSpace(s.RecapPrefix), "/")
		if prefix != "" {
			prefix += "/"
		}
		recapNo = fmt.Sprintf("%s%s/%d", prefix, romawi[month.Month()], month.Year())
	}
	set("A3", "ISP: "+s.IspName, st.bold)
	set("A4", "Nama Reseller: "+s.ResellerName, st.bold)
	set("A5", fmt.Sprintf("Periode: %s %d", bulanID[month.Month()], month.Year()), st.bold)
	set("A6", "Nomor Rekap: "+recapNo, st.bold)
	set("A7", "Tanggal "+indoDate(reportDate), st.bold)

	// A. Transactions
	_ = f.SetCellStyle(sh, "A9", "I9", st.sectionA)
	set("A9", "A. TRANSAKSI END USER", st.sectionA)
	headers := []string{"No", "ID Pelanggan", "Nama Pelanggan", "Periode Tagihan", "Tagihan (Rp)", "Pembayaran Diterima (Rp)", "Bandwith (Mbps)", "Tanggal Bayar", "Status/Referensi"}
	for i, hd := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 10)
		set(cell, hd, st.head)
	}
	_ = f.SetRowHeight(sh, 10, 30)

	r := 11
	for i, row := range rows {
		rs := strconv.Itoa(r)
		set("A"+rs, i+1, st.cellC)
		set("B"+rs, row.CustomerID, st.cellC)
		set("C"+rs, row.Name, st.cellL)
		set("D"+rs, strings.ToUpper(bulanID[row.Period.Month()]), st.cellC)
		set("E"+rs, row.Amount, st.cellRp)
		set("F"+rs, row.Received, st.cellRp)
		set("G"+rs, row.Bandwidth, st.cellC)
		if row.PaidAt != nil {
			set("H"+rs, row.PaidAt.In(time.Local), st.cellDate)
		} else {
			set("H"+rs, "-", st.cellC)
		}
		set("I"+rs, row.Status, st.cellC)
		r++
	}
	lastData := r - 1
	if len(rows) == 0 {
		rs := strconv.Itoa(r)
		_ = f.MergeCell(sh, "A"+rs, "I"+rs)
		_ = f.SetCellStyle(sh, "A"+rs, "I"+rs, st.cellC)
		set("A"+rs, "Tidak ada transaksi pada periode ini", st.cellC)
		lastData = r
		r++
	}

	// TOTAL row (blank spacer like the template)
	r++
	tr := strconv.Itoa(r)
	_ = f.MergeCell(sh, "A"+tr, "D"+tr)
	_ = f.SetCellStyle(sh, "A"+tr, "I"+tr, st.totalL)
	set("A"+tr, "TOTAL", st.totalL)
	formula("E"+tr, fmt.Sprintf("SUM(E11:E%d)", lastData), st.totalRp)
	formula("F"+tr, fmt.Sprintf("SUM(F11:F%d)", lastData), st.totalRp)
	_ = f.SetRowHeight(sh, r, 18)

	// B. Reconciliation
	r += 3
	rr := strconv.Itoa(r)
	_ = f.MergeCell(sh, "A"+rr, "H"+rr)
	_ = f.SetCellStyle(sh, "A"+rr, "H"+rr, st.section)
	set("A"+rr, "B. REKONSILIASI DAN PEMBAGIAN HASIL", st.section)

	pctStyle := st.recPctInt
	if s.IspShare != math.Trunc(s.IspShare) {
		pctStyle = st.recPctDec
	}
	ispShare := s.IspShare / 100
	bhpLabel := fmt.Sprintf("BHP dan USO %s%%", strconv.FormatFloat(s.BhpUsoRate, 'f', -1, 64))

	base := r + 1 // row of "Total penerimaan end user"
	ref := func(off int) string { return fmt.Sprintf("F%d", base+off) }
	type recLine struct {
		label string
		value interface{} // number, or string starting with "=" for a formula
		style int
	}
	lines := []recLine{
		{"Total penerimaan end user", "=F" + tr, st.recRp},
		{"Penyesuaian/administrasi/refund (jika ada)", m.Adjustment, st.recRp},
		{"Total penerimaan setelah penyesuaian", "=" + ref(0) + "-" + ref(1), st.recRpBold},
		{bhpLabel, fmt.Sprintf("=ROUND(%s*%s,0)", ref(2), strconv.FormatFloat(s.BhpUsoRate/100, 'f', -1, 64)), st.recRp},
		{"Dasar pembagian hasil", "=" + ref(2) + "-" + ref(3), st.recRpBold},
		{"Persentase ISP", ispShare, pctStyle},
		{"Hak ISP", fmt.Sprintf("=ROUND(%s*%s,0)", ref(4), ref(5)), st.recRp},
		{"Persentase Reseller", "=1-" + ref(5), pctStyle},
		{"Hak Reseller", "=" + ref(4) + "-" + ref(6), st.recRpBold},
		{"Koreksi/utang periode sebelumnya", m.PrevCorrection, st.recRp},
		{"Total hak reseller periode ini", "=" + ref(8) + "+" + ref(9), st.recRpBold},
		{"Pembayaran reseller periode ini", "=" + ref(10), st.recRpBold},
	}
	if m.ResellerPayment != nil {
		lines[11].value = *m.ResellerPayment
	}
	for i, ln := range lines {
		row := strconv.Itoa(base + i)
		_ = f.MergeCell(sh, "A"+row, "E"+row)
		_ = f.SetCellStyle(sh, "A"+row, "E"+row, st.recL)
		set("A"+row, ln.label, st.recL)
		if fx, ok := ln.value.(string); ok && strings.HasPrefix(fx, "=") {
			formula("F"+row, fx[1:], ln.style)
		} else {
			set("F"+row, ln.value, ln.style)
		}
	}

	// C. Confirmation
	r = base + len(lines)
	cr := strconv.Itoa(r)
	_ = f.MergeCell(sh, "A"+cr, "H"+cr)
	_ = f.SetCellStyle(sh, "A"+cr, "H"+cr, st.section)
	set("A"+cr, "C. KONFIRMASI", st.section)
	set(fmt.Sprintf("A%d", r+1), "Rekap berdasarkan penerimaan pembayaran pelanggan akhir dan rekonsiliasi pada periode yang disebutkan.", st.plain)
	set(fmt.Sprintf("A%d", r+2), "BHP USO diisi sesuai perhitungan dan dasar yang berlaku.", st.plain)

	sig := r + 6
	place := strings.TrimSpace(s.Place)
	if place != "" {
		place += ", "
	}
	set(fmt.Sprintf("A%d", sig), place+indoDate(reportDate), st.plain)
	set(fmt.Sprintf("A%d", sig+2), s.IspName, st.plain)
	set(fmt.Sprintf("E%d", sig+2), s.ResellerSignerTitle, st.plain)
	set(fmt.Sprintf("A%d", sig+12), s.IspSignerName, st.bold)
	set(fmt.Sprintf("E%d", sig+12), s.ResellerSignerName, st.bold)
	set(fmt.Sprintf("A%d", sig+13), s.IspSignerTitle, st.plain)

	setPrintLandscape(f, sh, 10)

	return rekapRefs{
		Sheet:       sh,
		Received:    ref(2),
		Bhp:         ref(3),
		HakIsp:      ref(6),
		HakReseller: ref(10),
		Count:       len(rows),
	}, nil
}
