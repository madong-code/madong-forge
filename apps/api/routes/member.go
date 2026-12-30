package routes

import (
	handlermember "madong/apps/api/handlers/member"
)

// registerMemberRoutes mounts the 21 front-end member endpoints from PHP
// app/api/controller/member.
func registerMemberRoutes() {
	addRoute("GET", "/api/member/balance/all", true, handlermember.BalanceRecords)
	addRoute("GET", "/api/member/balance/record", true, handlermember.BalanceRecords)
	addRoute("GET", "/api/member/points/level", true, handlermember.PointsLevel)
	addRoute("GET", "/api/member/points/record", true, handlermember.PointsRecord)
	addRoute("POST", "/api/member/points/sign", true, handlermember.PointsSign)
	addRoute("GET", "/api/member/points/total", true, handlermember.PointsTotal)
	addRoute("POST", "/api/member/sign", true, handlermember.Sign)
	addRoute("GET", "/api/member/sign/calendar", true, handlermember.SignCalendar)
	addRoute("POST", "/api/member/sign/resign", true, handlermember.ReSign)
	addRoute("GET", "/api/member/sign/statistics", true, handlermember.SignStatistics)
	addRoute("GET", "/api/member/sign/status", true, handlermember.SignStatus)
	addRoute("GET", "/api/member/user-info", true, handlermember.GetProfile)
	addRoute("POST", "/api/member/user/address/create", true, handlermember.CreateAddress)
	addRoute("DELETE", "/api/member/user/address/delete/{id}", false, handlermember.DeleteAddress)
	addRoute("GET", "/api/member/user/address/list", true, handlermember.AddressList)
	addRoute("PUT", "/api/member/user/address/update/{id}", false, handlermember.UpdateAddress)
	addRoute("POST", "/api/member/user/avatar", true, handlermember.UploadAvatar)
	addRoute("PUT", "/api/member/user/bind-phone", true, handlermember.BindPhone)
	addRoute("PUT", "/api/member/user/change-password", true, handlermember.ChangePassword)
	addRoute("PUT", "/api/member/user/update", true, handlermember.Update)
	addRoute("PUT", "/api/member/user/update-email", true, handlermember.UpdateEmail)
}
