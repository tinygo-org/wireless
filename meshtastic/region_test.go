package meshtastic

import (
	"testing"

	"tinygo.org/x/drivers/lora"
)

func TestFrequency(t *testing.T) {
	// Default slots from the Meshtastic docs, https://meshtastic.org/docs/overview/radio-settings/
	tests := []struct {
		region *Region
		preset Preset
		name   string
		slot   uint32
		want   uint32
	}{
		{&US, LongFast, "", 0, 906875000},
		{&US, MediumFast, "", 0, 913125000},
		{&US, ShortFast, "", 0, 918875000},
		{&US, LongFast, "", 1, 902125000},
		{&US, LongFast, "LongFast", 0, 906875000},
		{&EU868, LongFast, "", 0, 869525000},
	}
	for _, tt := range tests {
		got, err := tt.region.Frequency(tt.preset, tt.name, tt.slot)
		if err != nil {
			t.Fatal(err)
		}
		if got != tt.want {
			t.Errorf("%s %s: got %d want %d", tt.region.Name, tt.preset, got, tt.want)
		}
	}
}

func TestFrequencyNarrow(t *testing.T) {
	if _, err := EU868.Frequency(ShortTurbo, "", 0); err != ErrRegion {
		t.Errorf("got %v want ErrRegion", err)
	}
}

func TestRegionByName(t *testing.T) {
	if r := RegionByName("EU_868"); r != &EU868 {
		t.Errorf("got %v", r)
	}
	if r := RegionByName("XX"); r != nil {
		t.Errorf("got %v", r)
	}
}

func TestModem(t *testing.T) {
	m := LongFast.Modem(false)
	want := Modem{250000, lora.Bandwidth_250_0, 11, lora.CodingRate4_5, 16}
	if m != want {
		t.Errorf("got %+v want %+v", m, want)
	}
	m = LongSlow.Modem(true)
	want = Modem{406250, lora.Bandwidth_406_25, 12, lora.CodingRate4_8, 12}
	if m != want {
		t.Errorf("got %+v want %+v", m, want)
	}
	if ShortTurbo.Modem(false).BandwidthHz != 500000 || ShortTurbo.Modem(false).SpreadingFactor != 7 {
		t.Error("ShortTurbo")
	}
	if LongModerate.String() != "LongMod" || Preset(99).String() != "LongFast" {
		t.Error("String")
	}
}
