package ocr

import "testing"

func TestParseTSV(t *testing.T) {
	tsv := "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n" +
		"1\t1\t0\t0\t0\t0\t0\t0\t800\t600\t-1\t\n" +
		"5\t1\t1\t1\t1\t1\t20\t130\t100\t20\t91.5\tRATE/LTR\n" +
		"5\t1\t1\t1\t1\t2\t250\t132\t90\t20\t88.0\t109.90\n" +
		"5\t1\t1\t1\t2\t1\t20\t160\t120\t20\t90\tVOLUME(L)\n" +
		"5\t1\t2\t1\t1\t1\t255\t161\t85\t20\t70\t13.19\n"
	o := ParseTSV(tsv)
	if len(o.Lines) != 3 || o.Lines[0].Text != "RATE/LTR 109.90" || o.Lines[0].Right != 340 {
		t.Fatalf("%+v", o.Lines)
	}
	if o.Text != "RATE/LTR 109.90\nVOLUME(L)\n13.19" {
		t.Fatalf("%q", o.Text)
	}
	if o.MeanConf < 84.8 || o.MeanConf > 84.9 {
		t.Fatalf("conf %v", o.MeanConf)
	}
}
