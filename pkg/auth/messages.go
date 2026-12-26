package auth

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgAuthFailed = model.LocalizedMessage{
		"zh-CN": "授权失败",
		"en-US": "Authorization failed",
		"zh-TW": "授權失敗",
		"ja":    "認証に失敗しました",
		"ko":    "인증에 실패했습니다",
		"es":    "Error de autorización",
		"pt-BR": "Falha na autorização",
		"id":    "Otorisasi gagal",
		"vi":    "Ủy quyền thất bại",
		"ru":    "Ошибка авторизации",
	}
	msgGoogleAuthError = model.LocalizedMessage{
		"zh-CN": "Google 返回错误：%s",
		"en-US": "Google returned an error: %s",
		"zh-TW": "Google 傳回錯誤：%s",
		"ja":    "Google がエラーを返しました: %s",
		"ko":    "Google에서 오류를 반환했습니다: %s",
		"es":    "Google devolvió un error: %s",
		"pt-BR": "O Google retornou um erro: %s",
		"id":    "Google mengembalikan kesalahan: %s",
		"vi":    "Google trả về lỗi: %s",
		"ru":    "Google вернул ошибку: %s",
	}
	msgAuthRetry = model.LocalizedMessage{
		"zh-CN": "关闭这个标签页，回到 Studio 重新授权。",
		"en-US": "Close this tab and try again in Studio.",
		"zh-TW": "關閉此分頁，返回 Studio 重新授權。",
		"ja":    "このタブを閉じ、Studio で認証をやり直してください。",
		"ko":    "이 탭을 닫고 Studio에서 다시 인증해 주세요.",
		"es":    "Cierra esta pestaña y vuelve a intentarlo en Studio.",
		"pt-BR": "Feche esta aba e tente novamente no Studio.",
		"id":    "Tutup tab ini dan coba lagi di Studio.",
		"vi":    "Đóng thẻ này rồi thử lại trong Studio.",
		"ru":    "Закройте эту вкладку и повторите авторизацию в Studio.",
	}
	msgAuthInvalid = model.LocalizedMessage{
		"zh-CN": "授权校验未通过",
		"en-US": "Could not verify authorization",
		"zh-TW": "授權驗證未通過",
		"ja":    "認証を確認できませんでした",
		"ko":    "인증을 확인하지 못했습니다",
		"es":    "No se pudo verificar la autorización",
		"pt-BR": "Não foi possível verificar a autorização",
		"id":    "Otorisasi tidak dapat diverifikasi",
		"vi":    "Không thể xác minh ủy quyền",
		"ru":    "Не удалось проверить авторизацию",
	}
	msgAuthStale = model.LocalizedMessage{
		"zh-CN": "授权链接可能已失效，或来自其他窗口。",
		"en-US": "The authorization link may have expired or come from another window.",
		"zh-TW": "授權連結可能已失效，或來自其他視窗。",
		"ja":    "認証リンクの有効期限が切れているか、別のウィンドウのリンクです。",
		"ko":    "인증 링크가 만료되었거나 다른 창의 링크일 수 있습니다.",
		"es":    "El enlace de autorización puede haber caducado o provenir de otra ventana.",
		"pt-BR": "O link de autorização pode ter expirado ou pertencer a outra janela.",
		"id":    "Tautan otorisasi mungkin kedaluwarsa atau berasal dari jendela lain.",
		"vi":    "Liên kết ủy quyền có thể đã hết hạn hoặc đến từ cửa sổ khác.",
		"ru":    "Ссылка авторизации могла устареть или быть открыта из другого окна.",
	}
	msgAuthIncomplete = model.LocalizedMessage{
		"zh-CN": "授权未完成",
		"en-US": "Authorization incomplete",
		"zh-TW": "授權未完成",
		"ja":    "認証が完了していません",
		"ko":    "인증이 완료되지 않았습니다",
		"es":    "Autorización incompleta",
		"pt-BR": "Autorização incompleta",
		"id":    "Otorisasi belum selesai",
		"vi":    "Ủy quyền chưa hoàn tất",
		"ru":    "Авторизация не завершена",
	}
	msgExchangeFailed = model.LocalizedMessage{
		"zh-CN": "未能从 Google 获取凭据：%s",
		"en-US": "Could not get credentials from Google: %s",
		"zh-TW": "無法從 Google 取得憑證：%s",
		"ja":    "Google から認証情報を取得できませんでした: %s",
		"ko":    "Google에서 인증 정보를 가져오지 못했습니다: %s",
		"es":    "No se pudieron obtener las credenciales de Google: %s",
		"pt-BR": "Não foi possível obter as credenciais do Google: %s",
		"id":    "Tidak dapat memperoleh kredensial dari Google: %s",
		"vi":    "Không thể lấy thông tin xác thực từ Google: %s",
		"ru":    "Не удалось получить учётные данные от Google: %s",
	}
	msgCheckProxy = model.LocalizedMessage{
		"zh-CN": "检查系统代理或 Studio 的「设置 → 网络代理」后重新授权。也可以复制地址栏中的链接，粘贴到 Studio 里重试。",
		"en-US": "Check your system proxy or the proxy settings in Studio, then try again. You can also copy the URL from the address bar and paste it into Studio.",
		"zh-TW": "檢查系統代理或 Studio 的「設定 → 網路代理」後重新授權。也可以複製網址列中的連結，貼到 Studio 重試。",
		"ja":    "システムプロキシまたは Studio のプロキシ設定を確認し、認証をやり直してください。アドレスバーの URL をコピーして Studio に貼り付けることもできます。",
		"ko":    "시스템 프록시 또는 Studio의 프록시 설정을 확인한 후 다시 인증해 주세요. 주소 표시줄의 URL을 복사하여 Studio에 붙여 넣어도 됩니다.",
		"es":    "Revisa el proxy del sistema o los ajustes de proxy de Studio y vuelve a intentarlo. También puedes copiar la URL de la barra de direcciones y pegarla en Studio.",
		"pt-BR": "Verifique o proxy do sistema ou as configurações de proxy do Studio e tente novamente. Você também pode copiar a URL da barra de endereços e colá-la no Studio.",
		"id":    "Periksa proksi sistem atau pengaturan proksi di Studio, lalu coba lagi. Anda juga dapat menyalin URL dari bilah alamat dan menempelkannya di Studio.",
		"vi":    "Kiểm tra proxy hệ thống hoặc cài đặt proxy trong Studio rồi thử lại. Bạn cũng có thể sao chép URL trên thanh địa chỉ và dán vào Studio.",
		"ru":    "Проверьте системный прокси или настройки прокси в Studio и повторите попытку. Также можно скопировать URL из адресной строки и вставить его в Studio.",
	}
	msgAuthOK = model.LocalizedMessage{
		"zh-CN": "授权成功",
		"en-US": "Authorization complete",
		"zh-TW": "授權成功",
		"ja":    "認証が完了しました",
		"ko":    "인증이 완료되었습니다",
		"es":    "Autorización completada",
		"pt-BR": "Autorização concluída",
		"id":    "Otorisasi selesai",
		"vi":    "Ủy quyền hoàn tất",
		"ru":    "Авторизация завершена",
	}
	msgAuthLinked = model.LocalizedMessage{
		"zh-CN": "已关联 Google 账号，正在同步额度。",
		"en-US": "Your Google account is linked. Studio is syncing your quota.",
		"zh-TW": "已連結 Google 帳號，Studio 正在同步額度。",
		"ja":    "Google アカウントを連携しました。Studio がクォータを同期しています。",
		"ko":    "Google 계정이 연결되었습니다. Studio에서 할당량을 동기화하고 있습니다.",
		"es":    "Tu cuenta de Google está vinculada. Studio está sincronizando tu cuota.",
		"pt-BR": "Sua conta do Google foi vinculada. O Studio está sincronizando sua cota.",
		"id":    "Akun Google terhubung. Studio sedang menyinkronkan kuota Anda.",
		"vi":    "Tài khoản Google đã được liên kết. Studio đang đồng bộ hạn mức của bạn.",
		"ru":    "Аккаунт Google привязан. Studio синхронизирует квоту.",
	}
	msgAuthClose = model.LocalizedMessage{
		"zh-CN": "可以关闭这个标签页，回到 Studio 继续使用。",
		"en-US": "You can close this tab and return to Studio.",
		"zh-TW": "可以關閉此分頁，返回 Studio 繼續使用。",
		"ja":    "このタブを閉じて Studio に戻れます。",
		"ko":    "이 탭을 닫고 Studio로 돌아가도 됩니다.",
		"es":    "Puedes cerrar esta pestaña y volver a Studio.",
		"pt-BR": "Você pode fechar esta aba e voltar ao Studio.",
		"id":    "Anda dapat menutup tab ini dan kembali ke Studio.",
		"vi":    "Bạn có thể đóng thẻ này và quay lại Studio.",
		"ru":    "Можно закрыть эту вкладку и вернуться в Studio.",
	}
)
