package kit

import s "github.com/egoist/mygo/style"

// Scheme 与 Studio 现有四组色板按相同的语义与顺序映射，所有颜色均为解析后的 sRGB 值。
type Scheme struct {
	Primary, Container, OnContainer, BrandMiddle                             s.Color
	Background, Surface, Low, Card, High, Border, VariantText                s.Color
	SecondaryContainer, Secondary, Tertiary, Error, Variant, Lowest, Highest s.Color
}

// PaletteSwatch 只预览内置色板，切换选中项时不覆盖其他色样。
func PaletteSwatch(id string) (accent, background s.Color) {
	pair := schemes[paletteName(id)]
	return s.LightDark(pair[0].Primary, pair[1].darkAccent()), s.LightDark(pair[0].Background, pair[1].Background)
}

// 深色模式用浅亮的同色系强调色，实心按钮仍用色板中的深色底。
func (p Scheme) darkAccent() s.Color {
	switch p.Primary {
	case s.Hex("#047857"):
		return s.Hex("#34D399")
	case s.Hex("#BE123C"):
		return s.Hex("#FB7185")
	default:
		return s.Hex("#38BDF8")
	}
}

var (
	skyBlue     = s.Hex("#0284C7")
	lightDanger = s.Hex("#C02E36")
	darkDanger  = s.Hex("#F3797B")
)

var schemes = map[string][2]Scheme{
	"white": {
		{
			skyBlue, s.Hex("#E0F2FE"), s.Hex("#075985"), s.Hex("#134E4A"),
			s.Hex("#FFFFFF"), s.Hex("#FFFFFF"), s.Hex("#F8FAFC"), s.Hex("#F8FAFC"),
			s.Hex("#FFFFFF"), s.Hex("#CBD5E1"), s.Hex("#334155"), s.Hex("#F1F5F9"),
			s.Hex("#334155"), s.Hex("#0D9488"), lightDanger, s.Hex("#F1F5F9"),
			s.Hex("#FFFFFF"), s.Hex("#E2E8F0"),
		},
		{
			s.Hex("#0369A1"), s.Hex("#075985"), s.Hex("#E0F2FE"), s.Hex("#CCFBF1"),
			s.Hex("#090D16"), s.Hex("#090D16"), s.Hex("#0D131F"), s.Hex("#111827"),
			s.Hex("#1E293B"), s.Hex("#475569"), s.Hex("#94A3B8"), s.Hex("#1E293B"),
			s.Hex("#94A3B8"), s.Hex("#0D9488"), darkDanger, s.Hex("#1E293B"),
			s.Hex("#05080F"), s.Hex("#334155"),
		},
	},
	"blue": {
		{
			skyBlue, s.Hex("#E0F2FE"), s.Hex("#075985"), s.Hex("#134E4A"),
			s.Hex("#DEE6EF"), s.Hex("#F0F6FA"), s.Hex("#F0F6FA"), s.Hex("#F0F6FA"),
			s.Hex("#E6EFF7"), s.Hex("#CBD5E1"), s.Hex("#334155"), s.Hex("#F0F6FA"),
			s.Hex("#334155"), s.Hex("#0D9488"), lightDanger, s.Hex("#E6EFF7"),
			s.Hex("#FFFFFF"), s.Hex("#CBD5E1"),
		},
		{
			s.Hex("#0369A1"), s.Hex("#075985"), s.Hex("#E0F2FE"), s.Hex("#CCFBF1"),
			s.Hex("#0B132B"), s.Hex("#0B132B"), s.Hex("#0E1734"), s.Hex("#141F3D"),
			s.Hex("#1C2B54"), s.Hex("#354E7D"), s.Hex("#94A3B8"), s.Hex("#1C2541"),
			s.Hex("#94A3B8"), s.Hex("#0D9488"), darkDanger, s.Hex("#1C2541"),
			s.Hex("#070D1D"), s.Hex("#2A3B66"),
		},
	},
	"green": {
		{
			s.Hex("#047857"), s.Hex("#D1FAE5"), s.Hex("#064E3B"), s.Hex("#064E3B"),
			s.Hex("#E4ECE6"), s.Hex("#F6FBF8"), s.Hex("#EDF7F1"), s.Hex("#F6FBF8"),
			s.Hex("#E4F0EB"), s.Hex("#CBDDD4"), s.Hex("#1B4332"), s.Hex("#ECFDF5"),
			s.Hex("#1B4332"), s.Hex("#059669"), lightDanger, s.Hex("#E4F0EB"),
			s.Hex("#FFFFFF"), s.Hex("#CDDFD7"),
		},
		{
			s.Hex("#047857"), s.Hex("#065F46"), s.Hex("#D1FAE5"), s.Hex("#A7F3D0"),
			s.Hex("#06140D"), s.Hex("#06140D"), s.Hex("#06110B"), s.Hex("#091C12"),
			s.Hex("#0F281B"), s.Hex("#2B5740"), s.Hex("#94A3B8"), s.Hex("#1A2C24"),
			s.Hex("#94A3B8"), s.Hex("#059669"), darkDanger, s.Hex("#0F281B"),
			s.Hex("#030B07"), s.Hex("#1B3D2B"),
		},
	},
	"red": {
		{
			s.Hex("#BE123C"), s.Hex("#FFE4E6"), s.Hex("#881337"), s.Hex("#881337"),
			s.Hex("#F2E7EA"), s.Hex("#FFFAFB"), s.Hex("#FFF5F7"), s.Hex("#FFFAFB"),
			s.Hex("#F7EBEF"), s.Hex("#E2D0D5"), s.Hex("#3F3A3A"), s.Hex("#FFF1F2"),
			s.Hex("#3F3A3A"), s.Hex("#E11D48"), lightDanger, s.Hex("#F7EBEF"),
			s.Hex("#FFFFFF"), s.Hex("#E5D5DA"),
		},
		{
			s.Hex("#BE123C"), s.Hex("#881337"), s.Hex("#FFE4E6"), s.Hex("#FECDD3"),
			s.Hex("#14080B"), s.Hex("#14080B"), s.Hex("#12070A"), s.Hex("#1A0D11"),
			s.Hex("#281116"), s.Hex("#5E2734"), s.Hex("#A8A29E"), s.Hex("#292524"),
			s.Hex("#A8A29E"), s.Hex("#E11D48"), darkDanger, s.Hex("#281116"),
			s.Hex("#0B0406"), s.Hex("#3B1A22"),
		},
	},
}
